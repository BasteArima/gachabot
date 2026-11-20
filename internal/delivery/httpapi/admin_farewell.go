package httpapi

import (
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"gachabot/internal/service/farewell"
)

// The closing wrap-up, read-only: what every player and chat would be sent.
// Sending lives elsewhere; these endpoints only let the owner look first.

func (s *Server) farewellReport(w http.ResponseWriter) *farewell.Report {
	rep, err := s.farewell.Report()
	if err != nil {
		log.Printf("[FAREWELL] не удалось собрать итоги: %v", err)
		writeErr(w, http.StatusInternalServerError, "не удалось собрать итоги")
		return nil
	}
	return rep
}

// GET /api/admin/farewell — totals, every player's nomination and every chat.
func (s *Server) handleAdminFarewell(w http.ResponseWriter, _ *http.Request) {
	rep := s.farewellReport(w)
	if rep == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"report":  rep,
		"summary": farewell.SummaryText(rep),
	})
}

// GET /api/admin/farewell/player/{id} — one player's wrap-up and its text.
func (s *Server) handleAdminFarewellPlayer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad player id")
		return
	}
	rep := s.farewellReport(w)
	if rep == nil {
		return
	}
	p := rep.PlayerByID(id)
	if p == nil {
		writeErr(w, http.StatusNotFound, "игрок не найден")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"player": p, "text": farewell.PlayerText(rep, p)})
}

// GET /api/admin/farewell/chat/{platform}/{chatId} — one chat's wrap-up and its text.
func (s *Server) handleAdminFarewellChat(w http.ResponseWriter, r *http.Request) {
	platform, chatID, err := chatParams(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad chat id")
		return
	}
	rep := s.farewellReport(w)
	if rep == nil {
		return
	}
	c := rep.ChatByID(platform, chatID)
	if c == nil {
		writeErr(w, http.StatusNotFound, "чат не найден")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chat": c, "text": farewell.ChatText(rep, c)})
}
