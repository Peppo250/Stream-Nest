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
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	multiaddr "github.com/multiformats/go-multiaddr"
)

const protocolID = "/streamnest-spike/1.0.0"
const keyFile = "spike_identity.key"

func main() {
	connectTo := flag.String("connect", "", "Peer ID to connect to (leave empty to just listen)")
	flag.Parse()

	ctx := context.Background()

	priv, err := loadOrCreateIdentity()
	if err != nil {
		log.Fatalf("identity error: %v", err)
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
		log.Fatalf("failed to create host: %v", err)
	}
	defer h.Close()

	fmt.Println("========================================")
	fmt.Println("Your Peer ID:")
	fmt.Println(h.ID().String())
	fmt.Println("\nListening Addresses (copy any of these to connect directly on LAN):")
	for _, addr := range h.Addrs() {
		fmt.Printf("  %s/p2p/%s\n", addr.String(), h.ID().String())
	}
	fmt.Println("========================================")

	// Kademlia DHT gives us peer discovery/routing across the public
	// internet using free, community-run bootstrap infrastructure —
	// no account, no central server we have to run ourselves.
	kadDHT, err := dht.New(ctx, h, dht.Mode(dht.ModeAuto))
	if err != nil {
		log.Fatalf("failed to create DHT: %v", err)
	}
	if err := kadDHT.Bootstrap(ctx); err != nil {
		log.Fatalf("DHT bootstrap failed: %v", err)
	}

	for _, addr := range dht.DefaultBootstrapPeers {
		pi, err := peer.AddrInfoFromP2pAddr(addr)
		if err != nil {
			continue
		}
		if err := h.Connect(ctx, *pi); err != nil {
			log.Printf("bootstrap connect failed (%s): %v", pi.ID, err)
			continue
		}
	}
	fmt.Println("Connected to DHT bootstrap nodes. Waiting a moment to warm up routing table...")
	time.Sleep(3 * time.Second) // Wait a brief moment for discovery table warming

	// Handler for incoming spike connections.
	h.SetStreamHandler(protocolID, func(s network.Stream) {
		defer s.Close()
		reader := bufio.NewReader(s)
		msg, err := reader.ReadString('\n')
		if err != nil {
			log.Printf("read error: %v", err)
			return
		}
		fmt.Printf("\n>>> Received from %s: %s\n", s.Conn().RemotePeer(), msg)
		reply := fmt.Sprintf("hello back from %s\n", h.ID().String())
		if _, err := s.Write([]byte(reply)); err != nil {
			log.Printf("write error: %v", err)
		}
	})

	if *connectTo == "" {
		fmt.Println("Listening for incoming connections. Press Ctrl+C to exit.")
		select {} // block forever
	}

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
			log.Fatalf("could not find peer via DHT (they may be offline or behind a strict firewall/NAT): %v", err)
		}
		fmt.Printf("Found peer! Addresses: %v\n", addrInfo.Addrs)
		h.Peerstore().AddAddrs(addrInfo.ID, addrInfo.Addrs, peerstore.PermanentAddrTTL)
	}

	stream, err := h.NewStream(ctx, targetID, protocolID)
	if err != nil {
		log.Fatalf("failed to open stream to peer: %v", err)
	}
	defer stream.Close()

	greeting := fmt.Sprintf("hello from %s\n", h.ID().String())
	if _, err := stream.Write([]byte(greeting)) ; err != nil {
		log.Fatalf("write failed: %v", err)
	}

	reply, err := bufio.NewReader(stream).ReadString('\n')
	if err != nil && err != io.EOF {
		log.Fatalf("failed to read reply: %v", err)
	}
	fmt.Printf(">>> Reply: %s\n", reply)
	fmt.Println("SUCCESS: two-way P2P communication confirmed.")
}

// loadOrCreateIdentity persists a keypair to disk so the Peer ID stays the
// same across restarts, mirroring how a real device identity would work —
// no account, just a key that lives on the device.
func loadOrCreateIdentity() (crypto.PrivKey, error) {
	data, err := os.ReadFile(keyFile)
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
	if err := os.WriteFile(keyFile, bytes, 0600); err != nil {
		return nil, err
	}
	return priv, nil
}

var _ = host.Host(nil) // keep import if unused
var _ = rand.Reader
