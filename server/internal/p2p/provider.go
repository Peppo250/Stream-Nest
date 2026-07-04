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
	host   host.Host
	dht    *dht.IpfsDHT
	ln     *StreamListener
	relays []peer.AddrInfo
}

func NewProvider(keyPath string) (*Provider, error) {
	priv, err := LoadOrCreateIdentity(keyPath)
	if err != nil {
		return nil, err
	}

	var relays []peer.AddrInfo
	seen := make(map[peer.ID]map[string]bool)

	for _, info := range dht.GetDefaultBootstrapPeerAddrInfos() {
		for _, addr := range info.Addrs {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			addrs := resolveAddrRecursive(ctx, addr)
			cancel()
			for _, resolved := range addrs {
				pi, err := peer.AddrInfoFromP2pAddr(resolved)
				if err == nil {
					if seen[pi.ID] == nil {
						seen[pi.ID] = make(map[string]bool)
					}
					for _, a := range pi.Addrs {
						aStr := a.String()
						if !seen[pi.ID][aStr] {
							seen[pi.ID][aStr] = true
							foundIndex := -1
							for idx, existing := range relays {
								if existing.ID == pi.ID {
									foundIndex = idx
									break
								}
							}
							if foundIndex >= 0 {
								relays[foundIndex].Addrs = append(relays[foundIndex].Addrs, a)
							} else {
								relays = append(relays, peer.AddrInfo{
									ID:    pi.ID,
									Addrs: []multiaddr.Multiaddr{a},
								})
							}
						}
					}
				}
			}
		}
	}

	log.Printf("p2p: resolved %d bootstrap relay candidate nodes", len(relays))
	for _, r := range relays {
		log.Printf("  resolved relay ID: %s", r.ID)
		for _, addr := range r.Addrs {
			log.Printf("    addr: %s", addr)
		}
	}

	h, err := libp2p.New(
		libp2p.Identity(priv),
		libp2p.ListenAddrStrings(
			"/ip4/0.0.0.0/tcp/0",
			"/ip4/0.0.0.0/udp/0/quic-v1",
			"/ip4/0.0.0.0/tcp/0/ws", // Listen on WebSockets too
		),
		libp2p.EnableRelay(),            // Enable Circuit Relay v2 client
		libp2p.EnableHolePunching(),     // Enable NAT hole punching
		libp2p.NATPortMap(),             // Enable UPnP/NAT-PMP port mapping
		libp2p.EnableAutoRelayWithStaticRelays(relays),
		libp2p.ForceReachabilityPrivate(),
	)
	if err != nil {
		return nil, err
	}

	return &Provider{host: h, relays: relays}, nil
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

	for _, pi := range p.relays {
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
			log.Printf("p2p: connected to %d peers", len(p.host.Network().Peers()))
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

func resolveAddrRecursive(ctx context.Context, addr multiaddr.Multiaddr) []multiaddr.Multiaddr {
	if !strings.Contains(addr.String(), "/dnsaddr/") {
		return []multiaddr.Multiaddr{addr}
	}

	addrs, err := madns.DefaultResolver.Resolve(ctx, addr)
	if err != nil {
		log.Printf("p2p: dnsaddr resolve failed for %s: %v", addr, err)
		return nil
	}

	var results []multiaddr.Multiaddr
	for _, a := range addrs {
		results = append(results, resolveAddrRecursive(ctx, a)...)
	}
	return results
}

var _ = fmt.Sprintf // placeholder if fmt ends up unused after edits
