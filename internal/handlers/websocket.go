package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
	"github.com/pulse-monitor/pulse/internal/models"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for development
	},
}

// WebSocketHub manages active WebSocket connections and broadcasts events.
type WebSocketHub struct {
	clients    map[*websocket.Conn]bool
	mu         sync.RWMutex
	register   chan *websocket.Conn
	unregister chan *websocket.Conn
	broadcast  chan models.Event
}

// NewWebSocketHub creates and starts a new WebSocket hub.
func NewWebSocketHub() *WebSocketHub {
	hub := &WebSocketHub{
		clients:    make(map[*websocket.Conn]bool),
		register:   make(chan *websocket.Conn),
		unregister: make(chan *websocket.Conn),
		broadcast:  make(chan models.Event, 256),
	}
	go hub.run()
	return hub
}

// run is the main event loop for the hub.
func (h *WebSocketHub) run() {
	for {
		select {
		case conn := <-h.register:
			h.mu.Lock()
			h.clients[conn] = true
			count := len(h.clients)
			h.mu.Unlock()
			log.Printf("WebSocket client connected (total: %d)", count)

		case conn := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[conn]; ok {
				delete(h.clients, conn)
				conn.Close()
			}
			count := len(h.clients)
			h.mu.Unlock()
			log.Printf("WebSocket client disconnected (total: %d)", count)

		case event := <-h.broadcast:
			data, err := json.Marshal(event)
			if err != nil {
				log.Printf("WARN: Failed to marshal event for broadcast: %v", err)
				continue
			}

			h.mu.RLock()
			clients := make([]*websocket.Conn, 0, len(h.clients))
			for conn := range h.clients {
				clients = append(clients, conn)
			}
			h.mu.RUnlock()

			for _, conn := range clients {
				if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
					// Client disconnected — schedule cleanup
					h.unregister <- conn
				}
			}
		}
	}
}

// Broadcast sends an event to all connected WebSocket clients.
func (h *WebSocketHub) Broadcast(event models.Event) {
	select {
	case h.broadcast <- event:
	default:
		log.Println("WARN: WebSocket broadcast channel full, dropping event")
	}
}

// HandleWebSocket upgrades the HTTP connection and registers the client.
func (h *WebSocketHub) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ERROR: WebSocket upgrade failed: %v", err)
		return
	}

	h.register <- conn

	// Read pump — watches for client disconnect
	go func() {
		defer func() {
			h.unregister <- conn
		}()
		for {
			// ReadMessage blocks until the client sends something or disconnects.
			// We don't care about incoming messages, just detect disconnects.
			if _, _, err := conn.ReadMessage(); err != nil {
				break
			}
		}
	}()
}

// ClientCount returns the number of connected WebSocket clients.
func (h *WebSocketHub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}
