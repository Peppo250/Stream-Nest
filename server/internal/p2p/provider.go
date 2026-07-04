package p2p

import (
	"context"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	multiaddr "github.com/multiformats/go-multiaddr"
	madns "github.com/multiformats/go-multiaddr-dns"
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
	for _, info := range dht.GetDefaultBootstrapPeerAddrInfos() {
		var resolvedAddrs []multiaddr.Multiaddr
		for _, addr := range info.Addrs {
			if strings.Contains(addr.String(), "/dnsaddr/") {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				addrs, err := madns.DefaultResolver.Resolve(ctx, addr)
				cancel()
				if err == nil {
					resolvedAddrs = append(resolvedAddrs, addrs...)
				} else {
					log.Printf("p2p: dnsaddr resolve failed for %s: %v", addr, err)
				}
			} else {
				resolvedAddrs = append(resolvedAddrs, addr)
			}
		}
		if len(resolvedAddrs) > 0 {
			relays = append(relays, peer.AddrInfo{
				ID:    info.ID,
				Addrs: resolvedAddrs,
			})
		}
	}

	log.Printf("p2p: resolved %d bootstrap relay candidate nodes", len(relays))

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
		libp2p.ForceReachabilityPrivate(),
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

	for _, pi := range dht.GetDefaultBootstrapPeerAddrInfos() {
		if err := p.host.Connect(ctx, pi); err != nil {
			log.Printf("p2p: bootstrap connect failed (%s): %v", pi.ID, err)
		}
	}

	log.Printf("p2p: your Peer ID is %s (share this to let others reach this server)", p.host.ID())

	go func() {
		for {
			time.Sleep(15 * time.Second)
			log.Printf("p2p: current active listening addresses:")
			for _, addr := range p.host.Addrs() {
				log.Printf("  %s/p2p/%s", addr.String(), p.host.ID().String())
			}
		}
	}()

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
