// Package contract defines stable gRPC wire names for the orchestrator.
package contract

const (
	WorkflowServiceName = "orchestrator.WorkflowService"
	HandleRequestRPC    = "HandleRequest"
	HandleRequestMethod = "/" + WorkflowServiceName + "/" + HandleRequestRPC

	DefaultA2AMethod = "/a2a.AgentService/HandleTask"
)
