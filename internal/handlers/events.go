package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/pulse-monitor/pulse/internal/cache"
	"github.com/pulse-monitor/pulse/internal/models"
)

// EventHandler handles event ingestion.
type EventHandler struct {
	DB    *sql.DB
	Cache *cache.Cache
	Hub   *WebSocketHub
}

// IngestEvent handles POST /events
func (h *EventHandler) IngestEvent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract API key from header
	apiKey := r.Header.Get("X-API-Key")
	if apiKey == "" {
		jsonError(w, "Missing X-API-Key header", http.StatusUnauthorized)
		return
	}

	// Parse request body
	var input models.EventInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		jsonError(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if input.Type == "" {
		jsonError(w, "Event type is required", http.StatusBadRequest)
		return
	}

	// Begin transaction for quota check + insert (prevents race conditions)
	tx, err := h.DB.Begin()
	if err != nil {
		log.Printf("ERROR: Failed to begin transaction: %v", err)
		jsonError(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	// Look up project by API key with row lock
	var project models.Project
	err = tx.QueryRow(`
		SELECT id, name, api_key, daily_quota, created_at 
		FROM projects 
		WHERE api_key = $1 
		FOR UPDATE
	`, apiKey).Scan(&project.ID, &project.Name, &project.APIKey, &project.DailyQuota, &project.CreatedAt)
	if err == sql.ErrNoRows {
		jsonError(w, "Invalid API key", http.StatusUnauthorized)
		return
	}
	if err != nil {
		log.Printf("ERROR: Failed to query project: %v", err)
		jsonError(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Check daily quota using SELECT FOR UPDATE to prevent concurrent bypass
	var todayCount int64
	err = tx.QueryRow(`
		SELECT COUNT(*) FROM events 
		WHERE project_id = $1 
		AND timestamp >= CURRENT_DATE
	`, project.ID).Scan(&todayCount)
	if err != nil {
		log.Printf("ERROR: Failed to count today's events: %v", err)
		jsonError(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	if todayCount >= int64(project.DailyQuota) {
		jsonError(w, fmt.Sprintf("Daily quota of %d events exceeded", project.DailyQuota), http.StatusTooManyRequests)
		return
	}

	// Insert the event
	var event models.Event
	payload := input.Payload
	if payload == nil {
		payload = json.RawMessage(`{}`)
	}

	err = tx.QueryRow(`
		INSERT INTO events (project_id, type, user_id, path, payload, timestamp) 
		VALUES ($1, $2, $3, $4, $5, NOW()) 
		RETURNING id, project_id, type, user_id, path, payload, timestamp
	`, project.ID, input.Type, input.UserID, input.Path, payload).Scan(
		&event.ID, &event.ProjectID, &event.Type,
		&event.UserID, &event.Path, &event.Payload, &event.Timestamp,
	)
	if err != nil {
		log.Printf("ERROR: Failed to insert event: %v", err)
		jsonError(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Commit transaction
	if err := tx.Commit(); err != nil {
		log.Printf("ERROR: Failed to commit transaction: %v", err)
		jsonError(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Invalidate analytics cache for this project
	cacheKey := fmt.Sprintf("analytics:%d", project.ID)
	if err := h.Cache.Delete(r.Context(), cacheKey); err != nil {
		log.Printf("WARN: Failed to invalidate cache: %v", err)
	}

	// Broadcast to WebSocket clients
	h.Hub.Broadcast(event)

	// Return the created event
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(event)
}

// jsonError writes a JSON error response.
func jsonError(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error":  message,
		"status": status,
	})
}

// jsonOK writes a JSON success response.
func jsonOK(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(data)
}

// getQueryParam gets a query parameter with a default value
func getQueryParam(r *http.Request, key, defaultVal string) string {
	val := r.URL.Query().Get(key)
	if val == "" {
		return defaultVal
	}
	return val
}

// unused but kept for clarity:
var _ = time.Now
