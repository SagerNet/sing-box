package libbox

import "github.com/sagernet/sing-box/daemon"

type NetBirdPingResult struct {
	LatencyMs   float64
	IsDirect    bool
	Endpoint    string
	RelayServer string
	Error       string
}

type NetBirdPingHandler interface {
	OnPingResult(result NetBirdPingResult)
	OnError(message string)
}

type NetBirdPingSession struct {
	streamSession
}

func netbirdPingResultFromGRPC(response *daemon.NetBirdPingResponse) NetBirdPingResult {
	return NetBirdPingResult{
		LatencyMs:   response.LatencyMs,
		IsDirect:    response.IsDirect,
		Endpoint:    response.Endpoint,
		RelayServer: response.RelayServer,
		Error:       response.Error,
	}
}
