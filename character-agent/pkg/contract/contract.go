// Package contract defines the A2A wire names implemented by character-agent.
package contract

const (
	ServiceName   = "a2a.AgentService"
	HandleTaskRPC = "HandleTask"

	HandleTaskMethod = "/" + ServiceName + "/" + HandleTaskRPC

	AgentStory      = "story-agent"
	AgentContinuity = "continuity-agent"
)
