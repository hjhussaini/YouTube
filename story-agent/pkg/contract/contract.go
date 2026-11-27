// Package contract defines the A2A wire names implemented by story-agent.
package contract

const (
	ServiceName   = "a2a.AgentService"
	HandleTaskRPC = "HandleTask"

	HandleTaskMethod = "/" + ServiceName + "/" + HandleTaskRPC

	AgentCharacter  = "character-agent"
	AgentContinuity = "continuity-agent"
)
