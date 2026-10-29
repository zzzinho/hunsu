package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"hunsu/internal/chat"
)

func (s *Server) sendVariants(w http.ResponseWriter, r *http.Request) {
	var in struct {
		chat.Turn
		Count int `json:"count"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, err)
		return
	}
	stream := &eventStream{w: w}
	stream.finish(s.chat.SendVariants(r.Context(), in.Turn, in.Count, stream.send))
}

func (s *Server) variants(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.chat.Variants())
}

func (s *Server) chooseVariant(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil {
		writeError(w, errBadID)
		return
	}
	if err := s.chat.ChooseVariant(id, r.URL.Query().Get("page")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) discardVariants(w http.ResponseWriter, r *http.Request) {
	if err := s.chat.DiscardVariants(); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) variantFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	files, err := s.chat.VariantFiles(id)
	if err != nil {
		writeError(w, err)
		return
	}
	prefix := "/variant/" + r.PathValue("id") + "/"
	http.StripPrefix(prefix, designFiles(files)).ServeHTTP(w, r)
}
