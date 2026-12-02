package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/pulse-monitor/pulse/internal/cache"
	"github.com/pulse-monitor/pulse/internal/config"
	"github.com/pulse-monitor/pulse/internal/database"
	"github.com/pulse-monitor/pulse/internal/handlers"
	"github.com/pulse-monitor/pulse/internal/middleware"
)

func main() {
	migrateOnly := flag.Bool("migrate-only", false, "Run migrations and exit")
	seedOnly := flag.Bool("seed-only", false, "Seed demo data and exit")
	flag.Parse()

	// Load configuration
	cfg := config.Load()
	log.Println("🚀 Starting Pulse Monitoring Server...")

	// Connect to PostgreSQL
	db, err := database.Connect(cfg.DatabaseURL, cfg.DBMaxOpenConns, cfg.DBMaxIdleConns)
	if err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}
	defer db.Close()

	// Run migrations
	exePath, _ := os.Executable()
	migrationsDir := filepath.Join(filepath.Dir(exePath), "migrations")
	// Fallback to working directory for dev
	if _, err := os.Stat(migrationsDir); os.IsNotExist(err) {
		cwd, _ := os.Getwd()
		migrationsDir = filepath.Join(cwd, "migrations")
	}

	log.Println("📦 Running database migrations...")
	if err := database.Migrate(db, migrationsDir); err != nil {
		log.Fatalf("Migration failed: %v", err)
	}
	log.Println("✓ Migrations complete")

	if *migrateOnly {
		log.Println("Migration-only mode — exiting")
		return
	}

	if *seedOnly {
		seedDemoData(db)
		return
	}

	// Connect to Redis
	redisCache, err := cache.Connect(cfg.RedisURL)
	if err != nil {
		log.Fatalf("Redis connection failed: %v", err)
	}
	defer redisCache.Close()

	// Start WebSocket hub
	wsHub := handlers.NewWebSocketHub()

	// Initialize handlers
	eventHandler := &handlers.EventHandler{DB: db, Cache: redisCache, Hub: wsHub}
	analyticsHandler := &handlers.AnalyticsHandler{DB: db, Cache: redisCache}
	projectHandler := &handlers.ProjectHandler{DB: db}

	// Set up routes
	mux := http.NewServeMux()

	// API routes
	mux.HandleFunc("/events", eventHandler.IngestEvent)
	mux.HandleFunc("/analytics", analyticsHandler.GetAnalytics)
	mux.Handle("/projects", projectHandler)
	mux.Handle("/projects/", projectHandler)
	mux.HandleFunc("/ws", wsHub.HandleWebSocket)

	// Health check
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"ok","ws_clients":%d}`, wsHub.ClientCount())
	})

	// Serve dashboard static files
	dashboardDir := "dashboard"
	if _, err := os.Stat(dashboardDir); os.IsNotExist(err) {
		cwd, _ := os.Getwd()
		dashboardDir = filepath.Join(cwd, "dashboard")
	}
	mux.Handle("/dashboard/", http.StripPrefix("/dashboard/", http.FileServer(http.Dir(dashboardDir))))

	// Root redirect to dashboard
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/dashboard/", http.StatusTemporaryRedirect)
			return
		}
		http.NotFound(w, r)
	})

	// Apply middleware
	var handler http.Handler = mux
	handler = middleware.Logger(handler)
	handler = middleware.CORS(cfg.CORSOrigin)(handler)
	handler = middleware.Recovery(handler)

	// Start server
	addr := ":" + cfg.Port
	log.Printf("✓ Server listening on http://localhost%s", addr)
	log.Printf("  Dashboard: http://localhost%s/dashboard/", addr)
	log.Printf("  Health:    http://localhost%s/health", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

// seedDemoData creates a demo project for testing.
func seedDemoData(db *sql.DB) {
	apiKey := "pk_" + uuid.New().String()
	var id int
	err := db.QueryRow(`
		INSERT INTO projects (name, api_key, daily_quota)
		VALUES ('Demo App', $1, 10000)
		ON CONFLICT (api_key) DO NOTHING
		RETURNING id
	`, apiKey).Scan(&id)
	if err != nil {
		log.Printf("Seed: Demo project may already exist: %v", err)
		return
	}
	log.Printf("✓ Seeded demo project (id=%d, api_key=%s)", id, apiKey)
}
