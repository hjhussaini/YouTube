package app

import (
	"strconv"
	"strings"
)

// chatTurn is one message from the client-supplied transcript.
type chatTurn struct {
	Role    string
	Content string
}

// dialogueTopic classifies the question the assistant last asked so a short
// reply can be understood as the answer to that question.
type dialogueTopic int

const (
	topicNone dialogueTopic = iota
	topicSeriesDetails
	topicCharacterBrief
	topicEpisodeIdea
	topicEpisodeNumber
	topicSeriesSelection
	topicIntentChoice
	topicRunSelection
)

// conversationTurns parses the prior transcript the client sends in the
// "messages" payload field. The current message is not part of this list.
func conversationTurns(payload map[string]any) []chatTurn {
	switch raw := payload["messages"].(type) {
	case []any:
		turns := make([]chatTurn, 0, len(raw))
		for _, item := range raw {
			if turn, ok := chatTurnFrom(item); ok {
				turns = append(turns, turn)
			}
		}
		return turns
	case []map[string]any:
		turns := make([]chatTurn, 0, len(raw))
		for _, item := range raw {
			if turn, ok := chatTurnFrom(item); ok {
				turns = append(turns, turn)
			}
		}
		return turns
	default:
		return nil
	}
}

func chatTurnFrom(item any) (chatTurn, bool) {
	object, ok := item.(map[string]any)
	if !ok {
		return chatTurn{}, false
	}
	content := strings.TrimSpace(stringField(object, "content"))
	if content == "" {
		return chatTurn{}, false
	}
	role := strings.ToLower(strings.TrimSpace(stringField(object, "role")))
	return chatTurn{Role: role, Content: content}, true
}

// pendingTopic returns the kind of question the assistant asked most recently.
func pendingTopic(turns []chatTurn) dialogueTopic {
	var last string
	for i := len(turns) - 1; i >= 0; i-- {
		if turns[i].Role == "assistant" {
			last = normalizeMessage(turns[i].Content)
			break
		}
	}
	if last == "" {
		return topicNone
	}
	switch {
	case containsAny(last, "call the series", "series is it about") ||
		(strings.Contains(last, "series") && strings.Contains(last, "about")):
		return topicSeriesDetails
	case containsAny(last, "about the character", "character you'd like to create", "tell me about the character"):
		return topicCharacterBrief
	case containsAny(last, "idea for this episode"):
		return topicEpisodeIdea
	case containsAny(last, "which episode number", "episode number is this"):
		return topicEpisodeNumber
	case containsAny(last, "which series"):
		return topicSeriesSelection
	case containsAny(last, "start a series, work on a character", "work on a character, or add an episode"):
		return topicIntentChoice
	case containsAny(last, "which workflow run"):
		return topicRunSelection
	default:
		return topicNone
	}
}

func hasSeriesDescription(message string) bool {
	text := normalizeMessage(message)
	if text == "" {
		return false
	}
	return containsAny(text,
		"the series is about", "series is about", "the show is about", "show is about",
		"the series focuses", "series focuses", "the purpose is", "purpose is",
		"it is about", "it's about", "its about", "this is about",
	)
}

func hasSeriesIntentText(message string) bool {
	text := normalizeMessage(message)
	if text == "" {
		return false
	}
	return containsAny(text,
		"start a series", "start series", "start a new series",
		"create a series", "create series", "create a new series",
		"new series", "make a series", "make a new series",
		"begin a series", "begin a new series",
	)
}

func hasCharacterIntent(message string) bool {
	text := normalizeMessage(message)
	if text == "" {
		return false
	}
	return containsAny(text,
		"character", "chacter", "charactr", "charactor",
		"cast member", "protagonist",
	)
}

func hasEpisodeIntent(message string) bool {
	text := normalizeMessage(message)
	if text == "" {
		return false
	}
	return containsAny(text, "episode")
}

func hasStoryIntent(message string) bool {
	text := normalizeMessage(message)
	if text == "" {
		return false
	}
	return containsAny(text, "story", "script", "scene")
}

// wantsCharacterWork is true when the user is asking about a character and not
// asking for episode or story work at the same time.
func wantsCharacterWork(message string) bool {
	return hasCharacterIntent(message) && !hasEpisodeIntent(message) && !hasStoryIntent(message)
}

// seriesSlots gathers the series name and purpose from the answers that
// followed the last series request, plus the current message.
func seriesSlots(turns []chatTurn, current string) (name, purpose string) {
	for _, text := range seriesAnswerTexts(turns, current) {
		n, p := parseSeriesText(text)
		if n != "" {
			name = n
		}
		if p != "" {
			purpose = p
		}
	}
	return name, purpose
}

func seriesAnswerTexts(turns []chatTurn, current string) []string {
	start := -1
	for i := len(turns) - 1; i >= 0; i-- {
		if turns[i].Role != "user" {
			continue
		}
		if hasSeriesIntentText(turns[i].Content) || hasSeriesDescription(turns[i].Content) {
			start = i
			break
		}
	}
	if start < 0 {
		return []string{current}
	}
	texts := make([]string, 0, len(turns)-start+1)
	for _, turn := range turns[start:] {
		if turn.Role == "user" {
			texts = append(texts, turn.Content)
		}
	}
	return append(texts, current)
}

func parseSeriesText(text string) (name, purpose string) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", ""
	}
	lower := strings.ToLower(trimmed)

	for _, marker := range []string{"called ", "named ", "name is ", "title is ", "call it "} {
		idx := strings.Index(lower, marker)
		if idx < 0 {
			continue
		}
		candidate := strings.Trim(strings.TrimSpace(trimmed[idx+len(marker):]), "\"'")
		if candidate != "" {
			name = candidate
		}
		break
	}

	if idx := strings.Index(lower, " about "); idx >= 0 {
		purpose = strings.TrimSpace(trimmed[idx+len(" about "):])
	} else if strings.HasPrefix(lower, "about ") {
		purpose = strings.TrimSpace(trimmed[len("about "):])
	} else {
		for _, marker := range []string{" focuses on ", " focus on ", " purpose is ", " aim is ", " goal is "} {
			if idx := strings.Index(lower, marker); idx >= 0 {
				purpose = strings.TrimSpace(trimmed[idx+len(marker):])
				break
			}
		}
	}
	if purpose == "" && name == "" && containsAny(lower, "teach", "learn", "educat", "practice", "improve") {
		purpose = trimmed
	}

	if name == "" && purpose == "" && looksLikeSeriesName(trimmed) {
		name = strings.Trim(trimmed, "\"'")
	}
	return name, purpose
}

func looksLikeSeriesName(text string) bool {
	if text == "" || strings.HasSuffix(text, "?") {
		return false
	}
	lower := strings.ToLower(text)
	if containsAny(lower, "about", "teach", "learn", "help", "create", "start",
		"make", "work on", "series", "character", "episode", "story", "write",
		"purpose", "idea") {
		return false
	}
	return len(strings.Fields(text)) <= 8
}

// characterBrief returns the brief carried by a message, or "" when the
// message only expresses the intent to work on a character.
func characterBrief(message string) string {
	text := strings.TrimSpace(message)
	if text == "" {
		return ""
	}
	normalized := normalizeMessage(text)
	switch normalized {
	case "work on a character", "work on a chacter", "work on character",
		"create a character", "new character", "add a character",
		"define a character", "make a character", "start a character",
		"work on the character", "edit a character", "edit the character":
		return ""
	}
	if hasCharacterIntent(normalized) && len(strings.Fields(normalized)) <= 6 &&
		!containsAny(normalized, "named", "who", "with", "that", "is a", "was a") {
		return ""
	}
	return text
}

func firstNumber(text string) int {
	for _, field := range strings.Fields(text) {
		field = strings.Trim(field, ".,!?;:#")
		if number, err := strconv.Atoi(field); err == nil && number > 0 {
			return number
		}
	}
	return 0
}
