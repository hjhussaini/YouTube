// Package contract defines the A2A wire names implemented by continuity-agent.
package contract

const (
	ServiceName   = "a2a.AgentService"
	HandleTaskRPC = "HandleTask"

	HandleTaskMethod = "/" + ServiceName + "/" + HandleTaskRPC

	AgentStory     = "story-agent"
	AgentCharacter = "character-agent"
)
