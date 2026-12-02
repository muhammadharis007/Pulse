# Pulse

A real-time event monitoring and analytics server built with Go, PostgreSQL, and Redis, featuring a live WebSocket dashboard and a lightweight JavaScript SDK.

## Features

- **Event Ingestion**: HTTP endpoint (`POST /events`) for tracking application events with per-project API keys and daily quotas.
- **Real-Time Streaming**: WebSocket hub (`/ws`) that broadcasts incoming events to connected dashboard clients.
- **Analytics & Projects**: REST endpoints (`/analytics`, `/projects`) for querying metrics and managing projects.
- **Built-in Dashboard**: Static web UI served at `/dashboard/` for viewing live events and analytics.
- **JavaScript SDK**: Client-side tracking library in `sdk/pulse.js`.

## Tech Stack

- **Backend**: Go 1.22 (`net/http`, `gorilla/websocket`)
- **Database**: PostgreSQL 16
- **Cache**: Redis 7
- **Frontend**: Vanilla HTML/CSS/JS

## Getting Started

### Prerequisites

- Go 1.22+
- Docker & Docker Compose (for PostgreSQL and Redis)

### Setup

1. **Configure environment variables:**

   ```bash
   cp .env.example .env
   ```

2. **Start PostgreSQL and Redis:**

   ```bash
   make docker-up
   ```

3. **Run database migrations (optional, also runs automatically on server start):**

   ```bash
   make migrate
   ```

4. **Seed a demo project (optional):**

   ```bash
   make seed
   ```

5. **Start the server:**

   ```bash
   make run
   ```

The server listens on `http://localhost:8080` by default:
- **Dashboard**: `http://localhost:8080/dashboard/`
- **Health Check**: `http://localhost:8080/health`

## Project Structure

```text
├── cmd/server/       # Application entrypoint and routing
├── internal/         # Config, database, Redis cache, handlers, middleware, models
├── migrations/       # SQL database migrations
├── dashboard/        # Static web dashboard (HTML, CSS, JS)
├── sdk/              # Client-side JavaScript SDK (pulse.js)
├── docker-compose.yml
├── Makefile
└── .env.example
```

## Makefile Commands

| Command | Description |
| :--- | :--- |
| `make run` | Run the server |
| `make build` | Build binary to `bin/pulse-server.exe` |
| `make migrate` | Run database migrations and exit |
| `make seed` | Seed a demo project and exit |
| `make docker-up` | Start PostgreSQL and Redis containers |
| `make docker-down` | Stop containers |
| `make clean` | Remove build artifacts |

