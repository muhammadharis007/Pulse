package models

import (
	"encoding/json"
	"time"
)

// Project represents an app being monitored.
type Project struct {
	ID         int       `json:"id"`
	Name       string    `json:"name"`
	APIKey     string    `json:"api_key"`
	DailyQuota int       `json:"daily_quota"`
	CreatedAt  time.Time `json:"created_at"`
}

// Event represents a single tracked action within a project.
type Event struct {
	ID        int64           `json:"id"`
	ProjectID int             `json:"project_id"`
	Type      string          `json:"type"`
	UserID    *string         `json:"user_id,omitempty"`
	Path      *string         `json:"path,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	Timestamp time.Time       `json:"timestamp"`
}

// EventInput is the shape of the JSON body sent by the SDK.
type EventInput struct {
	Type    string          `json:"type"`
	UserID  *string         `json:"user_id,omitempty"`
	Path    *string         `json:"path,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// CreateProjectInput is the shape of the JSON body for creating a project.
type CreateProjectInput struct {
	Name       string `json:"name"`
	DailyQuota *int   `json:"daily_quota,omitempty"`
}

// AnalyticsResult holds aggregated analytics data for a project.
type AnalyticsResult struct {
	ProjectID    int                `json:"project_id"`
	TotalEvents  int64              `json:"total_events"`
	TodayEvents  int64              `json:"today_events"`
	ByType       map[string]int64   `json:"by_type"`
	ByHour       []HourBucket       `json:"by_hour"`
	RecentEvents []Event            `json:"recent_events"`
	GeneratedAt  time.Time          `json:"generated_at"`
}

// HourBucket holds the event count for a specific hour.
type HourBucket struct {
	Hour  string `json:"hour"`
	Count int64  `json:"count"`
}
