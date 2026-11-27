// Package contract defines web adapter HTTP routes and gateway wire names.
package contract

const (
	GatewayServiceName  = "gateway.GatewayService"
	HandleRequestMethod = "/" + GatewayServiceName + "/HandleRequest"

	RouteIndex        = "/"
	RouteLogin        = "/api/auth/login"
	RouteRefresh      = "/api/auth/refresh"
	RouteLogout       = "/api/auth/logout"
	RouteChat         = "/api/chat"
	RouteConfirmation = "/api/confirmation"
	RouteStatus       = "/api/status"
	RouteStream       = "/api/stream"
	RouteHealth       = "/healthz"

	SessionCookieName = "youtube_web_session"
)
