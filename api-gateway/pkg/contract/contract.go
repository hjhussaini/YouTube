// Package contract defines stable gRPC service and method names.
package contract

const (
	GatewayServiceName  = "gateway.GatewayService"
	HandleRequestMethod = "/" + GatewayServiceName + "/HandleRequest"

	AuthServiceName   = "auth.AuthService"
	AuthLoginMethod   = "/" + AuthServiceName + "/Login"
	AuthRefreshMethod = "/" + AuthServiceName + "/Refresh"
	AuthVerifyMethod  = "/" + AuthServiceName + "/VerifySession"
	AuthLogoutMethod  = "/" + AuthServiceName + "/Logout"

	OrchestratorServiceName  = "orchestrator.WorkflowService"
	OrchestratorHandleMethod = "/" + OrchestratorServiceName + "/HandleRequest"
)
