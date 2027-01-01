package wireguard

import (
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"

	"github.com/teapotovh/teapot/lib/wideevent"
)

const (
	OutcomePresent = "present"
	OutcomeAdded   = "added"
)

type WireguardWideEvent struct {
	wideevent.AlwaysEmit

	Node         string
	LocalIP      string
	IgnoredNodes []string
	Peers        []PeerWideEvent
}

func (e *WireguardWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type ConfigureWideEvent struct {
	wideevent.AlwaysEmit

	Updated bool
}

func (e *ConfigureWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type WireguardIPWideEvent struct {
	wideevent.AlwaysEmit

	IP      string
	Outcome string
	Removed []string
}

func (e *WireguardIPWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type PeerWideEvent struct {
	PublicKey  string
	Endpoint   string
	AllowedIPs []string
}

func peerWideEvents(peers []wgtypes.PeerConfig) []PeerWideEvent {
	out := make([]PeerWideEvent, 0, len(peers))
	for _, peer := range peers {
		endpoint := ""
		if peer.Endpoint != nil {
			endpoint = peer.Endpoint.String()
		}

		allowedIPs := make([]string, 0, len(peer.AllowedIPs))
		for _, ip := range peer.AllowedIPs {
			allowedIPs = append(allowedIPs, ip.String())
		}

		out = append(out, PeerWideEvent{
			PublicKey:  peer.PublicKey.String(),
			Endpoint:   endpoint,
			AllowedIPs: allowedIPs,
		})
	}

	return out
}
