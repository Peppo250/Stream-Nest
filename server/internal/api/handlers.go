package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/porchezhian/streamnest/server/internal/auth"
	sndb "github.com/porchezhian/streamnest/server/internal/db"
	"github.com/porchezhian/streamnest/server/internal/discovery"
	"github.com/porchezhian/streamnest/server/internal/library"
)

type API struct {
	DB         *sql.DB
	SharedRoot string
	Registry   *discovery.Registry
}

func New(db *sql.DB, sharedRoot string, registry *discovery.Registry) *API {
	return &API{DB: db, SharedRoot: sharedRoot, Registry: registry}
}

func (api *API) DiscoverHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(api.Registry.List())
	}
}

func (api *API) LoginHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Username, Password string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		user, err := sndb.GetUserByUsername(api.DB, body.Username)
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
	}
}

func (api *API) LibraryHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _ := auth.UserIDFromContext(r.Context())

		tree, err := library.BuildTree(api.SharedRoot)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		isOwner, err := sndb.IsOwner(api.DB, userID)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		if !isOwner {
			allowed, err := sndb.AccessibleFolderPaths(api.DB, userID)
			if err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			tree = library.FilterTree(tree, allowed)
			if tree == nil {
				tree = &library.Node{Name: "root", Path: "", IsDir: true}
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tree)
	}
}

func (api *API) StreamAccessWrapper(streamHandler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

		cleanRelPath := filepath.ToSlash(relPath)

		isOwner, err := sndb.IsOwner(api.DB, userID)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		if !isOwner {
			allowed, err := sndb.UserCanAccessFolder(api.DB, userID, cleanRelPath)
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
	})
}

func WithCORS(next http.Handler) http.Handler {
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
