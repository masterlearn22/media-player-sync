package sync

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Message represents a Watch-Party or Wireless Remote Control WebSocket frame.
type Message struct {
	Type      string  `json:"type"`
	Room      string  `json:"room"`
	SenderID  string  `json:"sender_id"`
	Device    string  `json:"device"`
	MediaID   int64   `json:"media_id,omitempty"`
	Title     string  `json:"title,omitempty"`
	Position  float64 `json:"position,omitempty"`
	Duration  float64 `json:"duration,omitempty"`
	IsPlaying bool    `json:"is_playing,omitempty"`
	Command   string  `json:"command,omitempty"`
	Value     float64 `json:"value,omitempty"`
	Timestamp int64   `json:"timestamp"`
}

// RoomSummary reports active room membership for UI discovery.
type RoomSummary struct {
	Room        string `json:"room"`
	ClientCount int    `json:"client_count"`
	HasDesktop  bool   `json:"has_desktop"`
	MediaID     int64  `json:"media_id,omitempty"`
	Title       string `json:"title,omitempty"`
	IsPlaying   bool   `json:"is_playing"`
}

type roomState struct {
	MediaID   int64
	Title     string
	Position  float64
	Duration  float64
	IsPlaying bool
	UpdatedAt time.Time
}

type client struct {
	id     string
	device string
	room   string
	conn   *websocket.Conn
	send   chan []byte
}

// Hub manages WebSocket rooms for Watch-Party sync and Mobile Remote Control.
type Hub struct {
	mu       sync.RWMutex
	rooms    map[string]map[*client]struct{}
	states   map[string]*roomState
	upgrader websocket.Upgrader
}

// NewHub constructs a ready-to-use WebSocket hub allowing LAN and local WebView origins.
func NewHub() *Hub {
	return &Hub{
		rooms:  make(map[string]map[*client]struct{}),
		states: make(map[string]*roomState),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		},
	}
}

// ServeWS upgrades an HTTP connection to a WebSocket client attached to the requested room.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	room := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("room")))
	if room == "" {
		room = "ROOM-101"
	}
	device := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("device")))
	if device == "" {
		device = "web"
	}
	clientID := strings.TrimSpace(r.URL.Query().Get("client_id"))
	if clientID == "" {
		clientID = fmtClientID(device)
	}

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade error: %v", err)
		return
	}

	c := &client{
		id:     clientID,
		device: device,
		room:   room,
		conn:   conn,
		send:   make(chan []byte, 64),
	}

	h.register(c)
	go h.writePump(c)
	h.readPump(c)
}

// ListRooms returns active WebSocket rooms and their connected peer summary.
func (h *Hub) ListRooms() []RoomSummary {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make([]RoomSummary, 0, len(h.rooms))
	for room, members := range h.rooms {
		summary := RoomSummary{
			Room:        room,
			ClientCount: len(members),
		}
		for m := range members {
			if m.device == "desktop" {
				summary.HasDesktop = true
			}
		}
		if st := h.states[room]; st != nil {
			summary.MediaID = st.MediaID
			summary.Title = st.Title
			summary.IsPlaying = st.IsPlaying
		}
		out = append(out, summary)
	}
	return out
}

func (h *Hub) register(c *client) {
	h.mu.Lock()
	members := h.rooms[c.room]
	if members == nil {
		members = make(map[*client]struct{})
		h.rooms[c.room] = members
	}
	members[c] = struct{}{}
	st := h.states[c.room]
	count := len(members)
	h.mu.Unlock()

	// Send current room playback state to the newly connected client if available.
	if st != nil && st.MediaID > 0 {
		pos := st.Position
		if st.IsPlaying {
			pos += time.Since(st.UpdatedAt).Seconds()
		}
		h.sendToClient(c, Message{
			Type:      "SYNC_STATE",
			Room:      c.room,
			SenderID:  "server",
			Device:    "server",
			MediaID:   st.MediaID,
			Title:     st.Title,
			Position:  pos,
			Duration:  st.Duration,
			IsPlaying: st.IsPlaying,
			Timestamp: time.Now().UnixMilli(),
		})
	}

	h.broadcast(c.room, nil, Message{
		Type:      "ROOM_INFO",
		Room:      c.room,
		SenderID:  c.id,
		Device:    c.device,
		Value:     float64(count),
		Timestamp: time.Now().UnixMilli(),
	})
}

func (h *Hub) unregister(c *client) {
	h.mu.Lock()
	members := h.rooms[c.room]
	var remaining int
	if members != nil {
		delete(members, c)
		remaining = len(members)
		if remaining == 0 {
			delete(h.rooms, c.room)
			delete(h.states, c.room)
		}
	}
	h.mu.Unlock()

	close(c.send)
	_ = c.conn.Close()

	if remaining > 0 {
		h.broadcast(c.room, nil, Message{
			Type:      "ROOM_INFO",
			Room:      c.room,
			SenderID:  c.id,
			Device:    c.device,
			Value:     float64(remaining),
			Timestamp: time.Now().UnixMilli(),
		})
	}
}

func (h *Hub) readPump(c *client) {
	defer h.unregister(c)

	c.conn.SetReadLimit(64 * 1024)
	_ = c.conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	})

	for {
		_, payload, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(70 * time.Second))

		var msg Message
		if err := json.Unmarshal(payload, &msg); err != nil {
			continue
		}

		msg.Room = c.room
		if msg.SenderID == "" {
			msg.SenderID = c.id
		}
		if msg.Device == "" {
			msg.Device = c.device
		}
		if msg.Timestamp == 0 {
			msg.Timestamp = time.Now().UnixMilli()
		}

		if msg.Type == "PING" {
			h.sendToClient(c, Message{
				Type:      "PONG",
				Room:      c.room,
				SenderID:  "server",
				Timestamp: time.Now().UnixMilli(),
			})
			continue
		}

		h.updateRoomState(msg)
		h.broadcast(c.room, c, msg)
	}
}

func (h *Hub) writePump(c *client) {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case data, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, data); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (h *Hub) updateRoomState(msg Message) {
	switch msg.Type {
	case "PLAY", "PAUSE", "SEEK", "CHANGE_MEDIA", "SYNC_STATE":
	default:
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	st := h.states[msg.Room]
	if st == nil {
		st = &roomState{}
		h.states[msg.Room] = st
	}
	if msg.MediaID > 0 {
		st.MediaID = msg.MediaID
	}
	if msg.Title != "" {
		st.Title = msg.Title
	}
	if msg.Duration > 0 {
		st.Duration = msg.Duration
	}
	st.Position = msg.Position
	switch msg.Type {
	case "PLAY":
		st.IsPlaying = true
	case "PAUSE":
		st.IsPlaying = false
	case "SYNC_STATE", "CHANGE_MEDIA":
		st.IsPlaying = msg.IsPlaying
	}
	st.UpdatedAt = time.Now()
}

func (h *Hub) broadcast(room string, exclude *client, msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}

	h.mu.RLock()
	members := h.rooms[room]
	targets := make([]*client, 0, len(members))
	for m := range members {
		if exclude != nil && m == exclude {
			continue
		}
		targets = append(targets, m)
	}
	h.mu.RUnlock()

	for _, t := range targets {
		select {
		case t.send <- data:
		default:
		}
	}
}

func (h *Hub) sendToClient(c *client, msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	select {
	case c.send <- data:
	default:
	}
}

func fmtClientID(device string) string {
	return device + "-" + time.Now().Format("150405.000")
}
