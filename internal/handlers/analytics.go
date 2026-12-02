package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/pulse-monitor/pulse/internal/cache"
	"github.com/pulse-monitor/pulse/internal/models"
)

// AnalyticsHandler handles analytics queries.
type AnalyticsHandler struct {
	DB    *sql.DB
	Cache *cache.Cache
}

// GetAnalytics handles GET /analytics?project_id=X
func (h *AnalyticsHandler) GetAnalytics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	projectIDStr := r.URL.Query().Get("project_id")
	if projectIDStr == "" {
		jsonError(w, "project_id query parameter is required", http.StatusBadRequest)
		return
	}

	projectID, err := strconv.Atoi(projectIDStr)
	if err != nil {
		jsonError(w, "project_id must be an integer", http.StatusBadRequest)
		return
	}

	// Verify project exists
	var exists bool
	if err := h.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM projects WHERE id = $1)", projectID).Scan(&exists); err != nil || !exists {
		jsonError(w, "Project not found", http.StatusNotFound)
		return
	}

	// Check Redis cache first
	cacheKey := fmt.Sprintf("analytics:%d", projectID)
	var cached models.AnalyticsResult
	found, err := h.Cache.Get(r.Context(), cacheKey, &cached)
	if err != nil {
		log.Printf("WARN: Cache get failed: %v", err)
	}
	if found {
		w.Header().Set("X-Cache", "HIT")
		jsonOK(w, cached)
		return
	}

	// Cache miss — query the database
	result := models.AnalyticsResult{
		ProjectID:   projectID,
		GeneratedAt: time.Now(),
	}

	// Total events
	h.DB.QueryRow("SELECT COUNT(*) FROM events WHERE project_id = $1", projectID).Scan(&result.TotalEvents)

	// Today's events
	h.DB.QueryRow("SELECT COUNT(*) FROM events WHERE project_id = $1 AND timestamp >= CURRENT_DATE", projectID).Scan(&result.TodayEvents)

	// Breakdown by type
	result.ByType = make(map[string]int64)
	rows, err := h.DB.Query("SELECT type, COUNT(*) FROM events WHERE project_id = $1 GROUP BY type ORDER BY COUNT(*) DESC", projectID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var eventType string
			var count int64
			if err := rows.Scan(&eventType, &count); err == nil {
				result.ByType[eventType] = count
			}
		}
	}

	// Events by hour (last 24 hours)
	result.ByHour = make([]models.HourBucket, 0)
	rows2, err := h.DB.Query(`
		SELECT 
			date_trunc('hour', timestamp) AS hour,
			COUNT(*) AS count
		FROM events 
		WHERE project_id = $1 AND timestamp >= NOW() - INTERVAL '24 hours'
		GROUP BY hour 
		ORDER BY hour ASC
	`, projectID)
	if err == nil {
		defer rows2.Close()
		for rows2.Next() {
			var bucket models.HourBucket
			var hourTime time.Time
			if err := rows2.Scan(&hourTime, &bucket.Count); err == nil {
				bucket.Hour = hourTime.Format("2006-01-02T15:04")
				result.ByHour = append(result.ByHour, bucket)
			}
		}
	}

	// Recent events (last 50)
	result.RecentEvents = make([]models.Event, 0)
	rows3, err := h.DB.Query(`
		SELECT id, project_id, type, user_id, path, payload, timestamp 
		FROM events 
		WHERE project_id = $1 
		ORDER BY timestamp DESC 
		LIMIT 50
	`, projectID)
	if err == nil {
		defer rows3.Close()
		for rows3.Next() {
			var ev models.Event
			if err := rows3.Scan(&ev.ID, &ev.ProjectID, &ev.Type, &ev.UserID, &ev.Path, &ev.Payload, &ev.Timestamp); err == nil {
				result.RecentEvents = append(result.RecentEvents, ev)
			}
		}
	}

	// Cache the result for 5 minutes
	if err := h.Cache.Set(r.Context(), cacheKey, result, cache.DefaultTTL); err != nil {
		log.Printf("WARN: Failed to cache analytics: %v", err)
	}

	w.Header().Set("X-Cache", "MISS")
	jsonOK(w, result)
}

// Ensure json import is used
var _ = json.Marshal
