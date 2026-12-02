package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/pulse-monitor/pulse/internal/models"
)

// ProjectHandler handles project CRUD operations.
type ProjectHandler struct {
	DB *sql.DB
}

// ServeHTTP routes project requests based on method and path.
func (h *ProjectHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Extract ID from path: /projects/ or /projects/{id}
	path := strings.TrimPrefix(r.URL.Path, "/projects")
	path = strings.TrimPrefix(path, "/")

	switch {
	case r.Method == http.MethodGet && path == "":
		h.ListProjects(w, r)
	case r.Method == http.MethodGet && path != "":
		h.GetProject(w, r, path)
	case r.Method == http.MethodPost && path == "":
		h.CreateProject(w, r)
	default:
		jsonError(w, "Not found", http.StatusNotFound)
	}
}

// CreateProject handles POST /projects
func (h *ProjectHandler) CreateProject(w http.ResponseWriter, r *http.Request) {
	var input models.CreateProjectInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		jsonError(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if input.Name == "" {
		jsonError(w, "Project name is required", http.StatusBadRequest)
		return
	}

	// Generate unique API key
	apiKey := "pk_" + uuid.New().String()

	dailyQuota := 10000
	if input.DailyQuota != nil && *input.DailyQuota > 0 {
		dailyQuota = *input.DailyQuota
	}

	var project models.Project
	err := h.DB.QueryRow(`
		INSERT INTO projects (name, api_key, daily_quota) 
		VALUES ($1, $2, $3) 
		RETURNING id, name, api_key, daily_quota, created_at
	`, input.Name, apiKey, dailyQuota).Scan(
		&project.ID, &project.Name, &project.APIKey, &project.DailyQuota, &project.CreatedAt,
	)
	if err != nil {
		log.Printf("ERROR: Failed to create project: %v", err)
		jsonError(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(project)
}

// ListProjects handles GET /projects
func (h *ProjectHandler) ListProjects(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(`
		SELECT p.id, p.name, p.api_key, p.daily_quota, p.created_at,
			COALESCE((SELECT COUNT(*) FROM events WHERE project_id = p.id), 0) as total_events,
			COALESCE((SELECT COUNT(*) FROM events WHERE project_id = p.id AND timestamp >= CURRENT_DATE), 0) as today_events
		FROM projects p 
		ORDER BY p.created_at DESC
	`)
	if err != nil {
		log.Printf("ERROR: Failed to list projects: %v", err)
		jsonError(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type ProjectWithStats struct {
		models.Project
		TotalEvents int64 `json:"total_events"`
		TodayEvents int64 `json:"today_events"`
	}

	projects := make([]ProjectWithStats, 0)
	for rows.Next() {
		var p ProjectWithStats
		if err := rows.Scan(&p.ID, &p.Name, &p.APIKey, &p.DailyQuota, &p.CreatedAt, &p.TotalEvents, &p.TodayEvents); err != nil {
			log.Printf("ERROR: Failed to scan project: %v", err)
			continue
		}
		projects = append(projects, p)
	}

	jsonOK(w, projects)
}

// GetProject handles GET /projects/{id}
func (h *ProjectHandler) GetProject(w http.ResponseWriter, r *http.Request, idStr string) {
	id, err := strconv.Atoi(idStr)
	if err != nil {
		jsonError(w, "Invalid project ID", http.StatusBadRequest)
		return
	}

	var project models.Project
	err = h.DB.QueryRow(`
		SELECT id, name, api_key, daily_quota, created_at 
		FROM projects WHERE id = $1
	`, id).Scan(&project.ID, &project.Name, &project.APIKey, &project.DailyQuota, &project.CreatedAt)
	if err == sql.ErrNoRows {
		jsonError(w, "Project not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("ERROR: Failed to get project: %v", err)
		jsonError(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	jsonOK(w, project)
}
