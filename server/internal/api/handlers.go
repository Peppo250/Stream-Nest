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
		var body struct{ Username, Password, DeviceID, DeviceLabel string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if body.DeviceID == "" {
			http.Error(w, "missing device id", http.StatusBadRequest)
			return
		}

		user, err := sndb.GetUserByUsername(api.DB, body.Username)
		if err != nil || sndb.VerifyPassword(user, body.Password) != nil {
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}

		deviceStatus, err := sndb.UpsertDevice(api.DB, body.DeviceID, user.ID, body.DeviceLabel)
		if err != nil {
			http.Error(w, "device registration failed", http.StatusInternalServerError)
			return
		}

		token, err := auth.GenerateToken(user.ID, body.DeviceID, deviceStatus)
		if err != nil {
			http.Error(w, "token generation failed", http.StatusInternalServerError)
			return
		}

		json.NewEncoder(w).Encode(map[string]interface{}{
			"token":        token,
			"isOwner":      user.IsOwner,
			"deviceStatus": deviceStatus,
		})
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

func (api *API) SaveProgressHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _ := auth.UserIDFromContext(r.Context())

		var body sndb.Progress
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		// Same permission check used for streaming — don't let a user
		// record progress on a file they can't actually access.
		isOwner, err := sndb.IsOwner(api.DB, userID)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !isOwner {
			allowed, err := sndb.UserCanAccessFolder(api.DB, userID, body.FilePath)
			if err != nil || !allowed {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}

		if err := sndb.SaveProgress(api.DB, userID, body); err != nil {
			http.Error(w, "failed to save progress", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (api *API) GetAllProgressHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _ := auth.UserIDFromContext(r.Context())
		progress, err := sndb.GetAllProgress(api.DB, userID)
		if err != nil {
			http.Error(w, "failed to load progress", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(progress)
	}
}

func (api *API) LogActivityHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _ := auth.UserIDFromContext(r.Context())

		var body struct {
			FilePath string `json:"filePath"`
			Event    string `json:"event"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		// Same permission check used for streaming/progress — don't let a user
		// record activity on a file they can't actually access.
		isOwner, err := sndb.IsOwner(api.DB, userID)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !isOwner {
			allowed, err := sndb.UserCanAccessFolder(api.DB, userID, body.FilePath)
			if err != nil || !allowed {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}

		if err := sndb.LogActivity(api.DB, userID, body.FilePath, body.Event); err != nil {
			http.Error(w, "invalid event or logging failed", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (api *API) GetActivityLogHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _ := auth.UserIDFromContext(r.Context())

		isOwner, err := sndb.IsOwner(api.DB, userID)
		if err != nil || !isOwner {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		logData, err := sndb.GetActivityLog(api.DB, 200)
		if err != nil {
			http.Error(w, "failed to load activity log", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(logData)
	}
}

func (api *API) ListDevicesHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _ := auth.UserIDFromContext(r.Context())
		isOwner, err := sndb.IsOwner(api.DB, userID)
		if err != nil || !isOwner {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		devices, err := sndb.ListDevices(api.DB)
		if err != nil {
			http.Error(w, "failed to load devices", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(devices)
	}
}

func (api *API) ApproveDeviceHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _ := auth.UserIDFromContext(r.Context())
		isOwner, err := sndb.IsOwner(api.DB, userID)
		if err != nil || !isOwner {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var body struct{ DeviceID string `json:"deviceId"` }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := sndb.SetDeviceStatus(api.DB, body.DeviceID, "trusted"); err != nil {
			http.Error(w, "failed to approve device", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (api *API) RevokeDeviceHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _ := auth.UserIDFromContext(r.Context())
		isOwner, err := sndb.IsOwner(api.DB, userID)
		if err != nil || !isOwner {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var body struct{ DeviceID string `json:"deviceId"` }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := sndb.SetDeviceStatus(api.DB, body.DeviceID, "revoked"); err != nil {
			http.Error(w, "failed to revoke device", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
