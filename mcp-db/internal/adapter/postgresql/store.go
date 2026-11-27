package postgresql

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schemaFiles embed.FS

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func (s *Store) Migrate(ctx context.Context) error {
	schema, err := schemaFiles.ReadFile("schema.sql")
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, string(schema), pgx.QueryExecModeSimpleProtocol)
	return err
}

func (s *Store) Seed(ctx context.Context, tools []entity.Tool, grants map[string][]string, credentialHashes map[string]string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, item := range tools {
		scope := strings.Join(item.RequiredScope, ",")
		_, err := tx.Exec(ctx, `
			INSERT INTO tool_catalog (tool_name, entity, action, access_mode,
			                          required_scope, approval_aware, description)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (tool_name) DO UPDATE SET
				entity = EXCLUDED.entity,
				action = EXCLUDED.action,
				access_mode = EXCLUDED.access_mode,
				required_scope = EXCLUDED.required_scope,
				approval_aware = EXCLUDED.approval_aware,
				description = EXCLUDED.description`,
			item.Name, item.Entity, item.Action, item.AccessMode, scope, item.ApprovalAware, item.Description)
		if err != nil {
			return err
		}
	}

	for agent, hash := range credentialHashes {
		_, err := tx.Exec(ctx, `
			INSERT INTO agent_registry (agent_name, credential_hash, status)
			VALUES ($1, $2, $3)
			ON CONFLICT (agent_name) DO UPDATE SET
				credential_hash = EXCLUDED.credential_hash,
				status = EXCLUDED.status,
				updated_at = now()`, agent, hash, entity.AgentStatusActive)
		if err != nil {
			return err
		}
	}

	for agent, names := range grants {
		if _, ok := credentialHashes[agent]; !ok {
			continue
		}
		var agentID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM agent_registry WHERE agent_name = $1`, agent).Scan(&agentID); err != nil {
			return err
		}
		for _, name := range names {
			if _, err := tx.Exec(ctx, `
				INSERT INTO agent_tools (agent_id, tool_name)
				VALUES ($1, $2)
				ON CONFLICT (agent_id, tool_name) DO NOTHING`, agentID, name); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) ListGrantedTools(ctx context.Context, agentID string) ([]entity.Tool, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.tool_name, c.entity, c.action, c.access_mode, c.required_scope,
		       c.approval_aware, coalesce(c.description, '')
		FROM agent_tools t
		JOIN tool_catalog c ON c.tool_name = t.tool_name
		WHERE t.agent_id = $1
		ORDER BY c.tool_name`, agentID)
	if err != nil {
		return nil, entity.ErrUnavailable
	}
	defer rows.Close()

	tools := []entity.Tool{}
	for rows.Next() {
		var item entity.Tool
		var scope string
		if err := rows.Scan(&item.Name, &item.Entity, &item.Action, &item.AccessMode,
			&scope, &item.ApprovalAware, &item.Description); err != nil {
			return nil, entity.ErrUnavailable
		}
		item.RequiredScope = strings.Split(scope, ",")
		tools = append(tools, item)
	}
	if err := rows.Err(); err != nil {
		return nil, entity.ErrUnavailable
	}
	return tools, nil
}

func (s *Store) GetGrantedTool(ctx context.Context, agentID string, toolName string) (entity.Tool, error) {
	var item entity.Tool
	var scope string
	err := s.pool.QueryRow(ctx, `
		SELECT c.tool_name, c.entity, c.action, c.access_mode, c.required_scope,
		       c.approval_aware, coalesce(c.description, '')
		FROM agent_tools t
		JOIN tool_catalog c ON c.tool_name = t.tool_name
		WHERE t.agent_id = $1 AND c.tool_name = $2`, agentID, toolName).
		Scan(&item.Name, &item.Entity, &item.Action, &item.AccessMode,
			&scope, &item.ApprovalAware, &item.Description)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Tool{}, entity.ErrDenied
		}
		return entity.Tool{}, entity.ErrUnavailable
	}
	item.RequiredScope = strings.Split(scope, ",")
	return item, nil
}

func (s *Store) Record(ctx context.Context, audit entity.Audit) error {
	var agentID any
	var userID any
	if audit.AgentID != "" {
		agentID = audit.AgentID
	}
	if audit.UserID != "" {
		userID = audit.UserID
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO tool_audit_log (agent_id, tool_name, user_scope, outcome, detail)
		VALUES ($1, $2, $3, $4, $5)`, agentID, audit.ToolName, userID, audit.Outcome, audit.Detail)
	return err
}

func (s *Store) Execute(ctx context.Context, call entity.ToolCall, tool entity.Tool) (map[string]any, error) {
	if tool.AccessMode == entity.AccessRead && mutatingAction(tool.Action) {
		return nil, entity.ErrDenied
	}
	switch call.Name {
	case "users.get_identity":
		return s.getIdentity(ctx, call)
	case "series.create":
		return s.createSeries(ctx, call)
	case "series.get":
		return s.getSeries(ctx, call)
	case "series.list":
		return s.listSeries(ctx, call)
	case "series.update":
		return s.updateSeries(ctx, call)
	case "episodes.create":
		return s.createEpisode(ctx, call)
	case "episodes.get":
		return s.getEpisode(ctx, call)
	case "episodes.list":
		return s.listEpisodes(ctx, call)
	case "episodes.update_status":
		return s.updateEpisodeStatus(ctx, call)
	case "workflow_runs.create":
		return s.createRun(ctx, call)
	case "workflow_runs.get":
		return s.getRun(ctx, call)
	case "workflow_runs.list":
		return s.listRuns(ctx, call)
	case "workflow_runs.update_status":
		return s.updateRunStatus(ctx, call)
	case "workflow_tasks.create":
		return s.createTask(ctx, call)
	case "workflow_tasks.get":
		return s.getTask(ctx, call)
	case "workflow_tasks.list":
		return s.listTasks(ctx, call)
	case "workflow_tasks.update":
		return s.updateTask(ctx, call)
	case "approvals.create":
		return s.createApproval(ctx, call)
	case "approvals.list":
		return s.listApprovals(ctx, call)
	case "stories.create_draft":
		return s.createStory(ctx, call)
	case "stories.get":
		return s.getStory(ctx, call, false)
	case "stories.get_approved":
		return s.getStory(ctx, call, true)
	case "stories.list_versions":
		return s.listStories(ctx, call)
	case "stories.set_status":
		return s.setStoryStatus(ctx, call)
	case "story_characters.link":
		return s.linkStoryCharacter(ctx, call)
	case "story_characters.list":
		return s.listStoryCharacters(ctx, call)
	case "story_edit_requests.create":
		return s.createStoryEditRequest(ctx, call)
	case "story_edit_requests.update_status":
		return s.updateStoryEditRequest(ctx, call)
	case "titles.create":
		return s.createTitle(ctx, call)
	case "titles.list":
		return s.listTitles(ctx, call)
	case "titles.set_primary":
		return s.setPrimaryTitle(ctx, call)
	case "characters.create":
		return s.createCharacter(ctx, call)
	case "characters.get":
		return s.getCharacter(ctx, call)
	case "characters.list":
		return s.listCharacters(ctx, call)
	case "characters.update":
		return s.updateCharacter(ctx, call)
	case "characters.set_status":
		return s.setCharacterStatus(ctx, call)
	case "character_versions.create":
		return s.createCharacterVersion(ctx, call)
	case "character_versions.get":
		return s.getCharacterVersion(ctx, call, false)
	case "character_versions.get_approved":
		return s.getCharacterVersion(ctx, call, true)
	case "character_versions.list":
		return s.listCharacterVersions(ctx, call)
	case "character_versions.set_status":
		return s.setCharacterVersionStatus(ctx, call)
	case "character_attributes.upsert":
		return s.upsertCharacterAttribute(ctx, call)
	case "character_attributes.list":
		return s.listCharacterAttributes(ctx, call)
	case "character_attributes.delete":
		return s.deleteCharacterAttribute(ctx, call)
	case "character_accessories.upsert":
		return s.upsertCharacterAccessory(ctx, call)
	case "character_accessories.list":
		return s.listCharacterAccessories(ctx, call)
	case "character_accessories.delete":
		return s.deleteCharacterAccessory(ctx, call)
	case "character_images.create":
		return s.createCharacterImage(ctx, call)
	case "character_images.list":
		return s.listCharacterImages(ctx, call)
	case "character_images.set_primary":
		return s.setPrimaryCharacterImage(ctx, call)
	case "character_images.archive":
		return s.archiveCharacterImage(ctx, call)
	case "character_edit_requests.create":
		return s.createCharacterEditRequest(ctx, call)
	case "character_edit_requests.update_status":
		return s.updateCharacterEditRequest(ctx, call)
	case "series_characters.link":
		return s.linkSeriesCharacter(ctx, call)
	case "series_characters.list":
		return s.listSeriesCharacters(ctx, call)
	case "canon_facts.create":
		return s.createCanonFact(ctx, call)
	case "canon_facts.get":
		return s.getCanonFact(ctx, call)
	case "canon_facts.list_active":
		return s.listActiveCanonFacts(ctx, call)
	case "canon_facts.set_status":
		return s.setCanonFactStatus(ctx, call)
	case "canon_facts.supersede":
		return s.supersedeCanonFact(ctx, call)
	case "continuity_checks.create":
		return s.createContinuityCheck(ctx, call)
	case "continuity_checks.get":
		return s.getContinuityCheck(ctx, call)
	case "continuity_conflicts.create":
		return s.createContinuityConflict(ctx, call)
	case "continuity_conflicts.list":
		return s.listContinuityConflicts(ctx, call)
	case "continuity_conflicts.resolve":
		return s.resolveContinuityConflict(ctx, call)
	case "timeline_events.create":
		return s.createTimelineEvent(ctx, call)
	case "timeline_events.list":
		return s.listTimelineEvents(ctx, call)
	case "continuity_notes.create":
		return s.createContinuityNote(ctx, call)
	case "continuity_notes.list":
		return s.listContinuityNotes(ctx, call)
	default:
		return nil, entity.ErrDenied
	}
}

func mutatingAction(action string) bool {
	return !strings.HasPrefix(action, "get") && !strings.HasPrefix(action, "list")
}
