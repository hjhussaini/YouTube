// Package gateway defines the stable gRPC wire names used by the CLI client.
package gateway

const (
	ServiceName         = "gateway.GatewayService"
	HandleRequestMethod = "/" + ServiceName + "/HandleRequest"
)
