package app

import (
	"strings"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
)

// conversationKind classifies a short social message so the assistant can reply
// in a natural, human tone instead of treating it as a broken workflow request.
type conversationKind int

const (
	conversationUnknown conversationKind = iota
	conversationGreeting
	conversationIdentity
	conversationCapabilities
	conversationWellbeing
	conversationThanks
	conversationFarewell
	conversationAcknowledgment
)

// conversationalReply returns a warm, human reply for social messages. It
// reports false when the message does not look like conversation, so normal
// workflow handling can continue.
func conversationalReply(userID string, payload map[string]any) (entity.Response, bool) {
	message := stringField(payload, "message", "text", "content")
	if message == "" {
		return entity.Response{}, false
	}
	kind := classifyMessage(message)
	if kind == conversationUnknown {
		return entity.Response{}, false
	}
	return entity.Response{
		Status:  entity.StatusCompleted,
		UserID:  userID,
		Message: conversationText(kind),
	}, true
}

func classifyMessage(message string) conversationKind {
	text := normalizeMessage(message)
	if text == "" {
		return conversationUnknown
	}
	switch {
	case containsAny(text, "who are you", "what are you", "your name", "introduce yourself", "who am i talking to", "what is this"):
		return conversationIdentity
	case containsAny(text, "what can you do", "what do you do", "how can you help", "how does this work", "what can i do", "capabilities", "your features"):
		return conversationCapabilities
	case containsAny(text, "how are you", "how is it going", "hows it going", "how are things"):
		return conversationWellbeing
	case containsAny(text, "thank you", "thanks", "thx", "appreciate it"):
		return conversationThanks
	case containsAny(text, "goodbye", "see you later", "talk later", "catch you later", "good night", "goodnight"):
		return conversationFarewell
	case !looksLikeWorkflowRequest(text) && isGreeting(text):
		return conversationGreeting
	case !looksLikeWorkflowRequest(text) && isAcknowledgment(text):
		return conversationAcknowledgment
	default:
		return conversationUnknown
	}
}

func conversationText(kind conversationKind) string {
	switch kind {
	case conversationGreeting:
		return "Hey! Good to see you. I'm your creative partner here — we can shape a series together, bring characters to life, and turn ideas into episodes. What are we working on today?"
	case conversationIdentity:
		return "I'm your creative assistant for this YouTube studio. Think of me as the person who keeps the whole pipeline moving: we can build a series, define characters, write episodes, and keep the story consistent as it grows. What would you like to start with?"
	case conversationCapabilities:
		return "Here's what I can help with: starting a new series, defining or refining characters, writing episode stories and titles, and keeping continuity straight across episodes. Tell me what you have in mind — even a rough idea is enough to begin."
	case conversationWellbeing:
		return "Doing well, thanks for asking! I'm ready to help you build something. What's on your mind — a new series, a character, or the next episode?"
	case conversationThanks:
		return "Anytime. I'm here whenever you want to keep building."
	case conversationFarewell:
		return "See you soon — your work will be right here when you're ready."
	case conversationAcknowledgment:
		return "Sounds good. Tell me what you'd like to do next."
	default:
		return "I'm here and ready to help. What would you like to work on?"
	}
}

func normalizeMessage(message string) string {
	text := strings.ToLower(strings.TrimSpace(message))
	text = strings.Trim(text, "!?.,;:'\"")
	text = strings.Join(strings.Fields(text), " ")
	return text
}

func isGreeting(text string) bool {
	switch text {
	case "hi", "hello", "hey", "yo", "howdy", "greetings", "hi there", "hello there", "hey there":
		return true
	}
	for _, prefix := range []string{"hi ", "hello ", "hey ", "good morning", "good afternoon", "good evening"} {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

func isAcknowledgment(text string) bool {
	switch text {
	case "ok", "okay", "cool", "great", "nice", "awesome", "sounds good", "got it", "perfect", "alright", "sure":
		return true
	default:
		return false
	}
}

func looksLikeWorkflowRequest(text string) bool {
	return containsAny(text,
		"episode", "series", "character", "story", "script", "title", "scene",
		"publish", "create", "write", "make", "generate", "edit", "draft",
	)
}

func containsAny(text string, phrases ...string) bool {
	for _, phrase := range phrases {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}
