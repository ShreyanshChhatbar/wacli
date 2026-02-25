package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/steipete/wacli/internal/app"
	"github.com/steipete/wacli/internal/store"
	wacliweb "github.com/steipete/wacli/web"
)

type Server struct {
	app *app.App
}

func NewServer(a *app.App) *Server {
	return &Server{app: a}
}

func (s *Server) Start(port int) error {
	mux := http.NewServeMux()

	// Static files from the web package
	mux.Handle("/", http.FileServer(http.FS(wacliweb.FS)))

	// API Routes
	mux.HandleFunc("/api/chats", s.handleChats)
	mux.HandleFunc("/api/messages", s.handleMessages)
	mux.HandleFunc("/api/contacts", s.handleContacts)

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Starting wacli Web UI on http://localhost%s\n", addr)
	return http.ListenAndServe(addr, mux)
}

func (s *Server) handleChats(w http.ResponseWriter, r *http.Request) {
	limitStr := r.URL.Query().Get("limit")
	limit := 1000
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = l
	}

	chats, err := s.app.DB().ListChats(r.URL.Query().Get("q"), limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(chats)
}

func (s *Server) handleMessages(w http.ResponseWriter, r *http.Request) {
	chatJID := r.URL.Query().Get("chat")
	if strings.TrimSpace(chatJID) == "" {
		http.Error(w, "chat param required", http.StatusBadRequest)
		return
	}

	limitStr := r.URL.Query().Get("limit")
	limit := 5000
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = l
	}

	msgs, err := s.app.DB().ListMessages(store.ListMessagesParams{
		ChatJID: chatJID,
		Limit:   limit,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Reverse so oldest is first (typical chat app flow)
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(msgs)
}

func (s *Server) handleContacts(w http.ResponseWriter, r *http.Request) {
	contacts, err := s.app.DB().SearchContacts(r.URL.Query().Get("q"), 100)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(contacts)
}
