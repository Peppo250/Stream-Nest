package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	multiaddr "github.com/multiformats/go-multiaddr"
	madns "github.com/multiformats/go-multiaddr-dns"
)

const protocolID = "/streamnest/1.0.0"
const clientKeyFile = "client_identity.key"

func main() {
	connectTo := flag.String("connect", "", "Peer ID or multiaddr of the StreamNest server to connect to")
	flag.Parse()

	if *connectTo == "" {
		log.Fatalf("Usage: go run main.go --connect <Peer ID or Multiaddr>")
	}

	ctx := context.Background()

	priv, err := loadOrCreateClientIdentity()
	if err != nil {
		log.Fatalf("identity error: %v", err)
	}

	var relays []peer.AddrInfo
	seen := make(map[peer.ID]map[string]bool)

	for _, info := range dht.GetDefaultBootstrapPeerAddrInfos() {
		for _, addr := range info.Addrs {
			ctxResolve, cancel := context.WithTimeout(ctx, 10*time.Second)
			addrs := resolveAddrRecursive(ctxResolve, addr)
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

	h, err := libp2p.New(
		libp2p.Identity(priv),
		libp2p.ListenAddrStrings(
			"/ip4/0.0.0.0/tcp/0",
			"/ip4/0.0.0.0/udp/0/quic-v1",
			"/ip4/0.0.0.0/tcp/0/ws", // Listen on WebSockets too
		),
		libp2p.EnableRelay(),
		libp2p.EnableHolePunching(),
		libp2p.NATPortMap(),
		libp2p.EnableAutoRelayWithStaticRelays(relays),
	)
	if err != nil {
		log.Fatalf("failed to create host: %v", err)
	}
	defer h.Close()

	kadDHT, err := dht.New(ctx, h, dht.Mode(dht.ModeAuto))
	if err != nil {
		log.Fatalf("failed to create DHT: %v", err)
	}
	if err := kadDHT.Bootstrap(ctx); err != nil {
		log.Fatalf("DHT bootstrap failed: %v", err)
	}

	for _, pi := range relays {
		if err := h.Connect(ctx, pi); err != nil {
			continue
		}
	}

	log.Printf("Bootstrapping complete. Connected to %d peers.", len(h.Network().Peers()))

	var targetID peer.ID
	var targetAddrInfo *peer.AddrInfo

	if strings.HasPrefix(*connectTo, "/") {
		maddr, err := multiaddr.NewMultiaddr(*connectTo)
		if err != nil {
			log.Fatalf("invalid multiaddr: %v", err)
		}
		targetAddrInfo, err = peer.AddrInfoFromP2pAddr(maddr)
		if err != nil {
			log.Fatalf("failed to parse AddrInfo from multiaddr: %v", err)
		}
		targetID = targetAddrInfo.ID
	} else {
		targetID, err = peer.Decode(*connectTo)
		if err != nil {
			log.Fatalf("invalid peer ID: %v", err)
		}
	}

	if targetAddrInfo != nil {
		fmt.Printf("Connecting directly to peer %s at %v...\n", targetID, targetAddrInfo.Addrs)
		h.Peerstore().AddAddrs(targetAddrInfo.ID, targetAddrInfo.Addrs, peerstore.PermanentAddrTTL)
	} else {
		fmt.Printf("Looking up peer %s via DHT...\n", targetID)
		var addrInfo *peer.AddrInfo
		var err error
		for attempt := 1; attempt <= 6; attempt++ {
			info, lookupErr := kadDHT.FindPeer(ctx, targetID)
			if lookupErr == nil {
				addrInfo = &info
				break
			}
			err = lookupErr
			fmt.Printf("  [Attempt %d/6] DHT lookup failed: %v. Retrying in 5s (warming up routing table)...\n", attempt, lookupErr)
			time.Sleep(5 * time.Second)
		}
		if addrInfo == nil {
			log.Fatalf("could not find peer via DHT: %v", err)
		}
		fmt.Printf("Found peer! Addresses: %v\n", addrInfo.Addrs)
		h.Peerstore().AddAddrs(addrInfo.ID, addrInfo.Addrs, peerstore.PermanentAddrTTL)
	}

	stream, err := h.NewStream(ctx, targetID, protocolID)
	if err != nil {
		log.Fatalf("failed to open stream to peer: %v", err)
	}
	defer stream.Close()

	// Write HTTP request to P2P stream
	req := "GET /library HTTP/1.1\r\nHost: streamnest\r\nConnection: close\r\n\r\n"
	fmt.Println(">>> Sending GET /library request over P2P...")
	if _, err := stream.Write([]byte(req)); err != nil {
		log.Fatalf("write failed: %v", err)
	}

	resp, err := io.ReadAll(stream)
	if err != nil && err != io.EOF {
		log.Fatalf("failed to read reply: %v", err)
	}
	fmt.Println("\n================= HTTP RESPONSE ================= ")
	fmt.Println(string(resp))
	fmt.Println("=================================================")
}

func loadOrCreateClientIdentity() (crypto.PrivKey, error) {
	data, err := os.ReadFile(clientKeyFile)
	if err == nil {
		return crypto.UnmarshalPrivateKey(data)
	}

	priv, _, err := crypto.GenerateKeyPair(crypto.Ed25519, -1)
	if err != nil {
		return nil, err
	}
	bytes, err := crypto.MarshalPrivateKey(priv)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(clientKeyFile, bytes, 0600); err != nil {
		return nil, err
	}
	return priv, nil
}

func resolveAddrRecursive(ctx context.Context, addr multiaddr.Multiaddr) []multiaddr.Multiaddr {
	if !strings.Contains(addr.String(), "/dnsaddr/") {
		return []multiaddr.Multiaddr{addr}
	}

	addrs, err := madns.DefaultResolver.Resolve(ctx, addr)
	if err != nil {
		return nil
	}

	var results []multiaddr.Multiaddr
	for _, a := range addrs {
		results = append(results, resolveAddrRecursive(ctx, a)...)
	}
	return results
}

var _ = bufio.Reader{}
var _ = rand.Reader
