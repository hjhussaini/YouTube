// Package app orchestrates the CLI terminal workflow.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"time"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
	"github.com/SaaS/YouTube/cli/internal/domain/usecase"
)

// Dependencies contains the interfaces used by the CLI application.
type Dependencies struct {
	Gateway       usecase.Gateway
	Sessions      usecase.SessionStore
	History       usecase.HistoryStore
	Input         usecase.Input
	Output        usecase.Output
	GatewayTarget string
	AppVersion    string
	RawOutput     bool
}

// CLI is the terminal application.
type CLI struct {
	gateway  usecase.Gateway
	sessions usecase.SessionStore
	history  usecase.HistoryStore
	input    usecase.Input
	output   usecase.Output
	state    state
}

type state struct {
	session  entity.Session
	context  entity.Context
	pending  *entity.Confirmation
	raw      bool
	messages []entity.Message
	target   string
	version  string
}

var secretPattern = regexp.MustCompile(`(?i)(token|password|secret|credential)\s*[:=]\s*\S+`)

// ExitCode maps an application error to a process exit code.
func ExitCode(err error) int {
	return entity.ExitCode(err)
}

// IsExpectedExit reports whether an error represents a clean shutdown.
func IsExpectedExit(err error) bool {
	return errors.Is(err, entity.ErrQuit) || errors.Is(err, entity.ErrInterrupted)
}

// New creates a CLI from dependencies.
func New(deps Dependencies) *CLI {
	version := deps.AppVersion
	if version == "" {
		version = "dev"
	}
	return &CLI{
		gateway:  deps.Gateway,
		sessions: deps.Sessions,
		history:  deps.History,
		input:    deps.Input,
		output:   deps.Output,
		state:    state{raw: deps.RawOutput, target: deps.GatewayTarget, version: version},
	}
}

// Run starts the interactive CLI loop.
func (c *CLI) Run(ctx context.Context) error {
	c.output.Println(ctx, fmt.Sprintf("YouTube CLI %s | gateway %s", c.state.version, c.state.target))
	c.output.Println(ctx, "Type /help for commands. Press Ctrl+D to exit.")

	if err := c.loadSession(ctx); err != nil {
		return err
	}
	c.loadTranscript(ctx)
	c.output.Println(ctx, FormatStatus(c.state.session, c.state.target))

	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%w: %w", entity.ErrInterrupted, err)
		}
		line, err := c.readLine(ctx, "you> ", false)
		if errors.Is(err, io.EOF) {
			c.output.Println(ctx, "bye")
			return nil
		}
		if err != nil {
			return err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "/") {
			handled, err := c.handleCommand(ctx, line)
			if errors.Is(err, entity.ErrCancelled) {
				continue
			}
			if err != nil {
				return err
			}
			if handled {
				continue
			}
		}
		message, err := c.readMessage(ctx, line)
		if err != nil {
			return err
		}
		if strings.TrimSpace(message) == "" {
			continue
		}
		if err := c.chat(ctx, message); err != nil {
			if errors.Is(err, entity.ErrCancelled) {
				continue
			}
			return err
		}
	}
}

func (c *CLI) loadSession(ctx context.Context) error {
	session, err := c.sessions.Load(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", entity.ErrProtocol, err)
	}
	if session.Empty() {
		return c.login(ctx)
	}
	c.state.session = session
	if session.Expired() {
		if err := c.refresh(ctx); err != nil {
			if errors.Is(err, entity.ErrAuthRequired) {
				if err := c.logout(ctx); err != nil {
					return err
				}
				return c.login(ctx)
			}
			return err
		}
	}
	return nil
}

func (c *CLI) handleCommand(ctx context.Context, line string) (bool, error) {
	cmd := ParseCommand(line)
	switch cmd.Name {
	case "help":
		c.output.Println(ctx, FormatHelp())
	case "quit", "exit":
		c.output.Println(ctx, "bye")
		return true, entity.ErrQuit
	case "login":
		if err := c.login(ctx); err != nil {
			return true, err
		}
	case "logout":
		if err := c.logout(ctx); err != nil {
			return true, err
		}
	case "status":
		c.output.Println(ctx, FormatStatus(c.state.session, c.state.target))
	case "refresh":
		if err := c.refresh(ctx); err != nil {
			if errors.Is(err, entity.ErrAuthRequired) {
				c.output.Println(ctx, "Session expired. Sign in again.")
				return true, c.login(ctx)
			}
			if !errors.Is(err, entity.ErrCancelled) && !errors.Is(err, entity.ErrInterrupted) {
				c.output.Println(ctx, "Refresh failed: "+Sanitize(err.Error()))
			}
			return true, err
		}
	case "new":
		c.clearTranscript(ctx)
		c.output.Println(ctx, "Started a fresh local transcript.")
	case "history":
		messages, err := c.recentHistory(ctx)
		if err != nil {
			c.output.Println(ctx, "History unavailable: "+Sanitize(err.Error()))
			return true, nil
		}
		c.output.Println(ctx, FormatHistory(messages))
	case "clear":
		if c.output.IsInteractive(ctx) {
			c.output.Print(ctx, "\x1b[2J\x1b[H")
		} else {
			c.output.Println(ctx, "Terminal clear requires an interactive terminal.")
		}
	case "raw":
		c.state.raw = !c.state.raw
		c.output.Printf(ctx, "Raw output: %t\n", c.state.raw)
	case "approve", "reject":
		if err := c.sendDecision(ctx, cmd.Name, cmd.Args, cmd.Raw); err != nil {
			return true, err
		}
	case "edit":
		if err := c.sendDecision(ctx, cmd.Name, cmd.Args, cmd.Raw); err != nil {
			return true, err
		}
	default:
		c.output.Println(ctx, "Unknown command: "+Sanitize(cmd.Name)+"\n\n"+FormatHelp())
	}
	return true, nil
}

func (c *CLI) login(ctx context.Context) error {
	username, err := c.readLine(ctx, "username: ", false)
	if err != nil {
		return err
	}
	password, err := c.readLine(ctx, "password: ", true)
	if err != nil {
		return err
	}
	req := AuthRequest(entity.ActionLogin, entity.Session{}, map[string]any{
		"username": username,
		"password": password,
	})
	resp, err := c.gatewayCall(ctx, req)
	if err != nil {
		return err
	}
	if resp.Status == entity.StatusError || resp.Status == entity.StatusAuthRequired {
		c.output.Println(ctx, FormatResponse(resp, c.state.raw))
		return fmt.Errorf("%w: login failed", entity.ErrAuthRequired)
	}
	session := resp.AuthResult()
	if !validAuthResult(resp, session) {
		return fmt.Errorf("%w: login response did not include complete session data", entity.ErrProtocol)
	}
	c.clearTranscript(ctx)
	if err := c.sessions.Save(ctx, session); err != nil {
		return fmt.Errorf("%w: save session: %w", entity.ErrProtocol, err)
	}
	c.state.session = session
	c.output.Println(ctx, "Signed in as "+session.Label())
	return nil
}

func (c *CLI) refresh(ctx context.Context) error {
	if c.state.session.RefreshToken == "" {
		return fmt.Errorf("%w: no refresh token available", entity.ErrAuthRequired)
	}
	req := AuthRequest(entity.ActionRefresh, c.state.session, map[string]any{
		"refresh_token": c.state.session.RefreshToken,
	})
	resp, err := c.gatewayCall(ctx, req)
	if err != nil {
		if errors.Is(err, entity.ErrAuthRequired) {
			c.clearSession(ctx)
		}
		return err
	}
	if resp.Status == entity.StatusError || resp.Status == entity.StatusAuthRequired {
		c.output.Println(ctx, FormatResponse(resp, c.state.raw))
		c.clearSession(ctx)
		return fmt.Errorf("%w: refresh failed", entity.ErrAuthRequired)
	}
	session := resp.AuthResult()
	if !validAuthResult(resp, session) {
		return fmt.Errorf("%w: refresh response did not include complete session data", entity.ErrProtocol)
	}
	if err := c.sessions.Save(ctx, session); err != nil {
		return fmt.Errorf("%w: save refreshed session: %w", entity.ErrProtocol, err)
	}
	c.state.session = session
	c.output.Println(ctx, "Session refreshed.")
	return nil
}

func (c *CLI) logout(ctx context.Context) error {
	if !c.state.session.Empty() {
		req := AuthRequest(entity.ActionLogout, c.state.session, map[string]any{
			"refresh_token": c.state.session.RefreshToken,
		})
		resp, err := c.gatewayCall(ctx, req)
		if errors.Is(err, entity.ErrCancelled) {
			return err
		}
		if err != nil {
			c.output.Println(ctx, "Logout request failed locally; tokens will still be cleared: "+Sanitize(err.Error()))
		} else if resp.Status == entity.StatusError {
			c.output.Println(ctx, FormatResponse(resp, c.state.raw))
		}
	}
	c.clearSession(ctx)
	c.clearTranscript(ctx)
	c.output.Println(ctx, "Signed out.")
	return nil
}

func (c *CLI) chat(ctx context.Context, message string) error {
	if c.state.session.Empty() {
		if err := c.login(ctx); err != nil {
			return err
		}
	}
	conversation := c.conversation()
	c.appendMessage(ctx, "you", message)
	req := WorkflowRequest(c.state.session, c.state.context, message, Decision{}, conversation)
	resp, err := c.workflow(ctx, req)
	if err != nil {
		return err
	}
	c.renderResponse(ctx, resp)
	return nil
}

func (c *CLI) sendDecision(ctx context.Context, name string, args []string, instruction string) error {
	if c.state.pending == nil {
		c.output.Println(ctx, "No pending confirmation.")
		return nil
	}
	decision := Decision{Action: name}
	if name == "edit" {
		targetType, targetID, found := c.matchTarget(args[0:])
		if !found {
			targetType, targetID = c.pendingTarget()
		} else {
			instruction = strings.TrimSpace(strings.TrimPrefix(instruction, args[0]))
		}
		decision.TargetType = targetType
		decision.TargetID = targetID
		decision.Instruction = strings.TrimSpace(instruction)
		if decision.Instruction == "" {
			c.output.Println(ctx, "Usage: /edit <instruction>")
			return nil
		}
	} else {
		targetType, targetID, err := c.resolveTarget(args)
		if err != nil {
			c.output.Println(ctx, Sanitize(err.Error()))
			return nil
		}
		decision.TargetType = targetType
		decision.TargetID = targetID
	}

	conversation := c.conversation()
	req := WorkflowRequest(c.state.session, c.state.context, "", decision, conversation)
	c.appendMessage(ctx, "you", "/"+name+" "+decision.TargetID)
	resp, err := c.workflow(ctx, req)
	if err != nil {
		return err
	}
	c.renderResponse(ctx, resp)
	return nil
}

func (c *CLI) workflow(ctx context.Context, req entity.GatewayRequest) (entity.GatewayResponse, error) {
	resp, err := c.gatewayCall(ctx, req)
	if err == nil && resp.Status != entity.StatusAuthRequired {
		return resp, nil
	}
	if errors.Is(err, entity.ErrCancelled) {
		return entity.GatewayResponse{}, err
	}
	if err != nil && !errors.Is(err, entity.ErrAuthRequired) {
		return entity.GatewayResponse{}, err
	}
	if err := c.refresh(ctx); err != nil {
		if errors.Is(err, entity.ErrCancelled) || errors.Is(err, entity.ErrInterrupted) {
			return entity.GatewayResponse{}, err
		}
		if !errors.Is(err, entity.ErrAuthRequired) {
			return entity.GatewayResponse{}, err
		}
		if loginErr := c.login(ctx); loginErr != nil {
			return entity.GatewayResponse{}, loginErr
		}
	}
	req = withToken(req, c.state.session)
	resp, err = c.gatewayCall(ctx, req)
	if err != nil {
		return entity.GatewayResponse{}, err
	}
	if resp.Status == entity.StatusAuthRequired {
		return entity.GatewayResponse{}, fmt.Errorf("%w: gateway still requires authentication", entity.ErrAuthRequired)
	}
	return resp, nil
}

func (c *CLI) gatewayCall(ctx context.Context, req entity.GatewayRequest) (entity.GatewayResponse, error) {
	callCtx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	if c.output.IsInteractive(callCtx) {
		c.output.Println(callCtx, "thinking…")
	}
	resp, err := c.gateway.HandleRequest(callCtx, req)
	if errors.Is(err, context.Canceled) && ctx.Err() == nil {
		c.output.Println(ctx, "cancelled")
		return entity.GatewayResponse{}, fmt.Errorf("%w: %w", entity.ErrCancelled, err)
	}
	return resp, err
}

func (c *CLI) renderResponse(ctx context.Context, resp entity.GatewayResponse) {
	if resp.Malformed || !knownStatus(resp.Status) {
		text := "protocol error: gateway response did not match the contract"
		c.output.Println(ctx, text)
		c.appendMessage(ctx, "assistant", text)
		return
	}
	if resp.Status == entity.StatusAuthRequired {
		c.output.Println(ctx, FormatResponse(resp, c.state.raw))
		return
	}
	c.applyResponseContext(resp)
	text := FormatResponse(resp, c.state.raw)
	c.output.Println(ctx, text)
	c.appendMessage(ctx, "assistant", text)
}

func (c *CLI) applyResponseContext(resp entity.GatewayResponse) {
	if resp.SeriesID != "" {
		c.state.context.SeriesID = resp.SeriesID
	}
	if resp.EpisodeNumber > 0 {
		c.state.context.EpisodeNumber = resp.EpisodeNumber
	}
	if resp.RunID != "" {
		c.state.context.RunID = resp.RunID
	}
	switch resp.Status {
	case entity.StatusAwaitingConfirmation:
		pending := &entity.Confirmation{
			TargetType:  resp.TargetType,
			TargetID:    resp.TargetID,
			Artifacts:   resp.Artifacts,
			Conflicts:   resp.Conflicts,
			NextActions: resp.NextActions,
		}
		if len(resp.Artifacts) > 0 {
			if pending.TargetType == "" {
				pending.TargetType = resp.Artifacts[0].Type
			}
			if pending.TargetID == "" {
				pending.TargetID = resp.Artifacts[0].ID
			}
		}
		c.state.pending = pending
	case entity.StatusCompleted, entity.StatusError:
		c.state.pending = nil
	}
}

func (c *CLI) resolveTarget(args []string) (string, string, error) {
	if len(args) > 0 {
		if targetType, targetID, ok := c.matchTarget(args); ok {
			return targetType, targetID, nil
		}
		return "", "", fmt.Errorf("unknown target: %s", Sanitize(args[0]))
	}
	targetType, targetID := c.pendingTarget()
	if targetID == "" {
		return "", "", errors.New("multiple pending targets; include a target ID")
	}
	return targetType, targetID, nil
}

func (c *CLI) matchTarget(args []string) (string, string, bool) {
	if len(args) == 0 || c.state.pending == nil {
		return "", "", false
	}
	requested := args[0]
	for _, artifact := range c.state.pending.Artifacts {
		if strings.HasPrefix(artifact.ID, requested) {
			return firstNonEmpty(artifact.Type, c.state.pending.TargetType), artifact.ID, true
		}
	}
	for _, conflict := range c.state.pending.Conflicts {
		if strings.HasPrefix(conflict.ID, requested) {
			return firstNonEmpty(c.state.pending.TargetType, "canon_conflict"), conflict.ID, true
		}
	}
	return "", "", false
}

func (c *CLI) pendingTarget() (string, string) {
	pending := c.state.pending
	if pending == nil {
		return "", ""
	}
	if pending.TargetID != "" {
		return pending.TargetType, pending.TargetID
	}
	if len(pending.Artifacts) == 1 {
		artifact := pending.Artifacts[0]
		return firstNonEmpty(artifact.Type, pending.TargetType), artifact.ID
	}
	if len(pending.Conflicts) == 1 && len(pending.Artifacts) == 0 {
		return firstNonEmpty(pending.TargetType, "canon_conflict"), pending.Conflicts[0].ID
	}
	return "", ""
}

func (c *CLI) readMessage(ctx context.Context, first string) (string, error) {
	current := strings.TrimRight(first, " \t")
	lines := []string{strings.TrimSuffix(current, "\\")}
	for strings.HasSuffix(current, "\\") {
		next, err := c.readLine(ctx, "... ", false)
		if err != nil {
			return "", err
		}
		current = strings.TrimRight(next, " \t")
		lines = append(lines, strings.TrimSuffix(current, "\\"))
	}
	return strings.Join(lines, "\n"), nil
}

func (c *CLI) readLine(ctx context.Context, prompt string, hidden bool) (string, error) {
	line, err := c.input.ReadLine(ctx, prompt, hidden)
	if err == nil {
		return line, nil
	}
	if errors.Is(err, io.EOF) {
		return "", err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "", fmt.Errorf("%w: %w", entity.ErrInterrupted, err)
	}
	return "", fmt.Errorf("%w: terminal input: %w", entity.ErrProtocol, err)
}

func (c *CLI) loadTranscript(ctx context.Context) {
	if c.history == nil {
		return
	}
	messages, err := c.history.Recent(ctx, maxConversationMessages)
	if err != nil {
		c.output.Println(ctx, "Warning: local history could not be loaded: "+Sanitize(err.Error()))
		return
	}
	if len(messages) > 0 {
		c.state.messages = messages
	}
}

func (c *CLI) conversation() []entity.Message {
	if len(c.state.messages) == 0 {
		return nil
	}
	return append([]entity.Message(nil), c.state.messages...)
}

func (c *CLI) appendMessage(ctx context.Context, role string, content string) {
	message := entity.Message{
		Role:    role,
		Content: redactSecrets(formatResponseMessage(content)),
		Time:    time.Now(),
	}
	c.state.messages = append(c.state.messages, message)
	if c.history == nil {
		return
	}
	if err := c.history.Append(ctx, message); err != nil {
		c.output.Println(ctx, "Warning: local history was not saved: "+Sanitize(err.Error()))
	}
}

func (c *CLI) recentHistory(ctx context.Context) ([]entity.Message, error) {
	if c.history == nil {
		return nil, nil
	}
	return c.history.Recent(ctx, 20)
}

func (c *CLI) clearTranscript(ctx context.Context) {
	c.state.context = entity.Context{}
	c.state.pending = nil
	c.state.messages = nil
	if c.history == nil {
		return
	}
	if err := c.history.Clear(ctx); err != nil {
		c.output.Println(ctx, "Warning: local history was not cleared: "+Sanitize(err.Error()))
	}
}

func (c *CLI) clearSession(ctx context.Context) {
	c.state.session = entity.Session{}
	if err := c.sessions.Clear(ctx); err != nil {
		c.output.Println(ctx, "Warning: local session was not cleared: "+Sanitize(err.Error()))
	}
}

func withToken(req entity.GatewayRequest, session entity.Session) entity.GatewayRequest {
	req.SessionToken = session.AccessToken
	return req
}

func validAuthResult(resp entity.GatewayResponse, session entity.Session) bool {
	return resp.Status != entity.StatusError &&
		!session.Empty() &&
		session.RefreshToken != "" &&
		session.User.ID != "" &&
		!session.ExpiresAt.IsZero()
}

func knownStatus(status string) bool {
	switch status {
	case entity.StatusAuthRequired, entity.StatusNeedsInput, entity.StatusInProgress,
		entity.StatusAwaitingConfirmation, entity.StatusCompleted, entity.StatusError:
		return true
	default:
		return false
	}
}

func formatResponseMessage(content string) string {
	return Sanitize(content)
}

func redactSecrets(text string) string {
	return secretPattern.ReplaceAllString(text, "$1=[redacted]")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
