package p2p

import (
	"context"
	"fmt"
	"log"
	"net"

	"github.com/libp2p/go-libp2p"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
)

type Provider struct {
	host host.Host
	dht  *dht.IpfsDHT
	ln   *StreamListener
}

func NewProvider(keyPath string) (*Provider, error) {
	priv, err := LoadOrCreateIdentity(keyPath)
	if err != nil {
		return nil, err
	}

	var relays []peer.AddrInfo
	for _, addr := range dht.DefaultBootstrapPeers {
		pi, err := peer.AddrInfoFromP2pAddr(addr)
		if err == nil {
			relays = append(relays, *pi)
		}
	}

	h, err := libp2p.New(
		libp2p.Identity(priv),
		libp2p.ListenAddrStrings(
			"/ip4/0.0.0.0/tcp/0",
			"/ip4/0.0.0.0/udp/0/quic-v1",
		),
		libp2p.EnableRelay(),        // Enable Circuit Relay v2 client
		libp2p.EnableHolePunching(), // Enable NAT hole punching
		libp2p.NATPortMap(),         // Enable UPnP/NAT-PMP port mapping
		libp2p.EnableAutoRelayWithStaticRelays(relays),
	)
	if err != nil {
		return nil, err
	}

	return &Provider{host: h}, nil
}

func (p *Provider) Listen() (net.Listener, error) {
	ctx := context.Background()

	kadDHT, err := dht.New(ctx, p.host, dht.Mode(dht.ModeAuto))
	if err != nil {
		return nil, err
	}
	if err := kadDHT.Bootstrap(ctx); err != nil {
		return nil, err
	}
	p.dht = kadDHT

	for _, addr := range dht.DefaultBootstrapPeers {
		pi, err := peer.AddrInfoFromP2pAddr(addr)
		if err != nil {
			continue
		}
		if err := p.host.Connect(ctx, *pi); err != nil {
			log.Printf("p2p: bootstrap connect failed (%s): %v", pi.ID, err)
		}
	}

	log.Printf("p2p: your Peer ID is %s (share this to let others reach this server)", p.host.ID())

	p.ln = NewStreamListener(p.host)
	return p.ln, nil
}

func (p *Provider) Name() string { return "p2p" }

func (p *Provider) Close() error {
	if p.ln != nil {
		p.ln.Close()
	}
	return p.host.Close()
}

// PeerID exposes this server's identity, e.g. for printing/display in
// a future settings screen ("your device ID is...").
func (p *Provider) PeerID() string {
	return p.host.ID().String()
}

var _ = fmt.Sprintf // placeholder if fmt ends up unused after edits
