package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"hunsu/internal/project"
)

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	listing, err := s.project.List()
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(listing)
}

func (s *Server) read(w http.ResponseWriter, r *http.Request) {
	data, err := s.project.Read(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("ETag", etag(data))
	w.Write(data)
}

// If-Match 가 있으면 화면이 읽은 뒤로 파일이 바뀌지 않았을 때만 쓴다.
func (s *Server) write(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	data, err := io.ReadAll(r.Body)
	switch match := r.Header.Get("If-Match"); {
	case err != nil:
	case match == "":
		err = s.project.Write(path, data)
	default:
		err = s.project.WriteIf(path, data, strings.Trim(match, `"`))
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("ETag", etag(data))
	w.WriteHeader(http.StatusNoContent)
}

func etag(data []byte) string { return `"` + project.Tag(data) + `"` }

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	if err := s.project.Create(r.URL.Query().Get("path")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (s *Server) addAsset(w http.ResponseWriter, r *http.Request) {
	if err := s.project.AddAsset(r.URL.Query().Get("name"), r.Body); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}
