package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/porchezhian/streamnest/server/internal/auth"
	sndb "github.com/porchezhian/streamnest/server/internal/db"
	"github.com/porchezhian/streamnest/server/internal/fsutil"
	"github.com/porchezhian/streamnest/server/internal/stream"
)

func main() {
	sharedRoot := os.Getenv("STREAMNEST_ROOT")
	if sharedRoot == "" {
		log.Fatal("set STREAMNEST_ROOT to the folder you want to share")
	}

	database, err := sndb.Open("streamnest.db")
	if err != nil {
		log.Fatalf("db open failed: %v", err)
	}
	defer database.Close()

	// One-time bootstrap: create an owner account if none exists yet.
	bootstrapOwner(database)

	streamHandler := stream.New(sharedRoot)

	mux := http.NewServeMux()

	// POST /login {username, password} -> {token}
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Username, Password string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		user, err := sndb.GetUserByUsername(database, body.Username)
		if err != nil || sndb.VerifyPassword(user, body.Password) != nil {
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}
		token, err := auth.GenerateToken(user.ID)
		if err != nil {
			http.Error(w, "token generation failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"token": token})
	})

	// Everything below requires a valid JWT.
	protected := http.NewServeMux()

	protected.HandleFunc("/library", func(w http.ResponseWriter, r *http.Request) {
		userID, _ := auth.UserIDFromContext(r.Context())

		tree, err := fsutil.BuildTree(sharedRoot)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		isOwner, err := sndb.IsOwner(database, userID)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		if !isOwner {
			allowed, err := sndb.AccessibleFolderPaths(database, userID)
			if err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			tree = fsutil.FilterTree(tree, allowed)
			if tree == nil {
				tree = &fsutil.Node{Name: "root", Path: "", IsDir: true}
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tree)
	})

	protected.Handle("/stream/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.UserIDFromContext(r.Context())
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		relPath := strings.TrimPrefix(r.URL.Path, "/stream/")
		if relPath == "" {
			http.Error(w, "missing file path", http.StatusBadRequest)
			return
		}

		// Normalize Windows backslashes in request path to forward slashes for matching
		cleanRelPath := filepath.ToSlash(relPath)

		isOwner, err := sndb.IsOwner(database, userID)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		if !isOwner {
			allowed, err := sndb.UserCanAccessFolder(database, userID, cleanRelPath)
			if err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			if !allowed {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}

		streamHandler.ServeHTTP(w, r)
	}))

	mux.Handle("/library", auth.Middleware(protected))
	mux.Handle("/stream/", auth.Middleware(protected))

	addr := ":8080"
	log.Printf("StreamNest server sharing %q — listening on %s", sharedRoot, addr)
	log.Fatal(http.ListenAndServe(addr, withCORS(mux)))
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5173")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Range")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Range, Content-Length, Accept-Ranges")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bootstrapOwner(database *sql.DB) {
	_, err := sndb.GetUserByUsername(database, "owner")
	if err == sndb.ErrInvalidCredentials {
		if _, err := sndb.CreateUser(database, "owner", "changeme123", true); err != nil {
			log.Printf("failed to bootstrap owner: %v", err)
			return
		}
		log.Println("Bootstrapped owner account -> username: owner / password: changeme123 (CHANGE THIS)")
	}
}
