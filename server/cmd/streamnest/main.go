package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/porchezhian/streamnest/server/internal/api"
	"github.com/porchezhian/streamnest/server/internal/auth"
	sndb "github.com/porchezhian/streamnest/server/internal/db"
	"github.com/porchezhian/streamnest/server/internal/discovery"
	"github.com/porchezhian/streamnest/server/internal/network"
	"github.com/porchezhian/streamnest/server/internal/stream"
)

func main() {
	sharedRoot := os.Getenv("STREAMNEST_ROOT")
	if sharedRoot == "" {
		log.Fatal("set STREAMNEST_ROOT to the folder you want to share")
	}

	dbPath := os.Getenv("STREAMNEST_DB")
	if dbPath == "" {
		dbPath = "streamnest.db"
	}

	database, err := sndb.Open(dbPath)
	if err != nil {
		log.Fatalf("db open failed on %s: %v", dbPath, err)
	}
	defer database.Close()

	sndb.BootstrapOwner(database)

	// Set up mDNS discovery
	ctx, cancelDiscovery := context.WithCancel(context.Background())
	defer cancelDiscovery()

	selfName := os.Getenv("STREAMNEST_NAME")
	if selfName == "" {
		selfName = "Porche's PC"
	}

	port := 8080
	if envPort := os.Getenv("STREAMNEST_PORT"); envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil {
			port = p
		}
	}

	mdnsServer, err := discovery.Advertise(selfName, port)
	if err != nil {
		log.Printf("mDNS advertise failed (continuing without discovery): %v", err)
	} else {
		defer mdnsServer.Shutdown()
		log.Println("Note: if peer discovery doesn't find other StreamNest servers, check that:")
		log.Println("  1. Your Wi-Fi network profile is set to 'Private' (not 'Public') in Windows Settings")
		log.Println("  2. Windows Firewall allows StreamNest through (a prompt may appear on first run)")
	}

	registry := discovery.NewRegistry()
	go func() {
		if err := discovery.Browse(ctx, registry, selfName); err != nil {
			log.Printf("mDNS browse failed: %v", err)
		}
	}()

	streamHandler := stream.New(sharedRoot)
	handlers := api.New(database, sharedRoot, registry)

	mux := http.NewServeMux()

	// POST /login -> JSON JWT token
	mux.HandleFunc("/login", handlers.LoginHandler())

	// GET /discover -> JSON list of active peers on the LAN
	mux.HandleFunc("/discover", handlers.DiscoverHandler())

	protected := http.NewServeMux()
	protected.HandleFunc("/library", handlers.LibraryHandler())
	protected.Handle("/stream/", handlers.StreamAccessWrapper(streamHandler))

	mux.Handle("/library", auth.Middleware(protected))
	mux.Handle("/stream/", auth.Middleware(protected))

	addr := ":" + strconv.Itoa(port)
	provider := network.NewLANProvider(addr)
	ln, err := provider.Listen()
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", addr, err)
	}
	defer provider.Close()

	log.Printf("StreamNest server sharing %q — listening on %s (Provider: %s)", sharedRoot, addr, provider.Name())
	log.Fatal(http.Serve(ln, api.WithCORS(mux)))
}
