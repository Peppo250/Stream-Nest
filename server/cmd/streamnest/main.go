package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/porchezhian/streamnest/server/internal/api"
	"github.com/porchezhian/streamnest/server/internal/auth"
	sndb "github.com/porchezhian/streamnest/server/internal/db"
	"github.com/porchezhian/streamnest/server/internal/discovery"
	"github.com/porchezhian/streamnest/server/internal/monitor"
	"github.com/porchezhian/streamnest/server/internal/network"
	"github.com/porchezhian/streamnest/server/internal/p2p"
	"github.com/porchezhian/streamnest/server/internal/stream"
	"github.com/porchezhian/streamnest/server/internal/ws"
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

	jwtSecret, err := sndb.GetOrCreateJWTSecret(database)
	if err != nil {
		log.Fatalf("failed to get/create JWT secret: %v", err)
	}
	auth.SetSecret(jwtSecret)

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

	statsHub := ws.NewHub()
	collector := monitor.NewCollector(&streamHandler.ActiveStreams)
	go ws.RunStatsBroadcast(statsHub, collector, 2*time.Second)

	mux := http.NewServeMux()

	// POST /login -> JSON JWT token
	mux.HandleFunc("/login", handlers.LoginHandler())

	// GET /discover -> JSON list of active peers on the LAN
	mux.HandleFunc("/discover", handlers.DiscoverHandler())

	protected := http.NewServeMux()
	protected.HandleFunc("/library", handlers.LibraryHandler())
	protected.Handle("/stream/", handlers.StreamAccessWrapper(streamHandler))
	protected.HandleFunc("/progress", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handlers.SaveProgressHandler()(w, r)
		} else {
			handlers.GetAllProgressHandler()(w, r)
		}
	})
	protected.HandleFunc("/activity", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handlers.LogActivityHandler()(w, r)
		} else {
			handlers.GetActivityLogHandler()(w, r)
		}
	})
	protected.HandleFunc("/ws/stats", func(w http.ResponseWriter, r *http.Request) {
		userID, _ := auth.UserIDFromContext(r.Context())
		isOwner, _ := sndb.IsOwner(database, userID)
		if !isOwner {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		statsHub.HandleWS(w, r)
	})
	protected.HandleFunc("/devices", handlers.ListDevicesHandler())
	protected.HandleFunc("/devices/approve", handlers.ApproveDeviceHandler())
	protected.HandleFunc("/devices/revoke", handlers.RevokeDeviceHandler())

	middleware := auth.Middleware(database)
	mux.Handle("/library", middleware(protected))
	mux.Handle("/stream/", middleware(protected))
	mux.Handle("/progress", middleware(protected))
	mux.Handle("/activity", middleware(protected))
	mux.Handle("/ws/stats", middleware(protected))
	mux.Handle("/devices", middleware(protected))
	mux.Handle("/devices/approve", middleware(protected))
	mux.Handle("/devices/revoke", middleware(protected))

	addr := ":" + strconv.Itoa(port)
	lanProvider := network.NewLANProvider(addr)
	lanListener, err := lanProvider.Listen()
	if err != nil {
		log.Fatalf("LAN provider failed: %v", err)
	}
	go func() {
		log.Printf("StreamNest server sharing %q — listening on LAN %s (Provider: %s)", sharedRoot, addr, lanProvider.Name())
		log.Fatal(http.Serve(lanListener, api.WithCORS(mux)))
	}()

	p2pProvider, err := p2p.NewProvider("p2p_identity.key")
	if err != nil {
		log.Fatalf("P2P provider setup failed: %v", err)
	}
	p2pListener, err := p2pProvider.Listen()
	if err != nil {
		log.Fatalf("P2P provider failed: %v", err)
	}
	defer p2pProvider.Close()

	log.Fatal(http.Serve(p2pListener, mux))
}
