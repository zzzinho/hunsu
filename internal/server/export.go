package server

import (
	"bytes"
	"cmp"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"hunsu/internal/export"
	"hunsu/internal/render"
)

const (
	// Chrome 이 한 번에 찍을 수 있는 높이에 맞춘다.
	exportHeight  = 16000
	exportTimeout = time.Minute
)

func (s *Server) exportZIP(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := export.ZIP(&buf, s.project); err != nil {
		writeError(w, err)
		return
	}
	attach(w, "application/zip", filepath.Base(s.project.Dir())+".zip", buf.Bytes())
}

func (s *Server) exportHTML(w http.ResponseWriter, r *http.Request) {
	page := r.URL.Query().Get("page")
	data, err := export.HTML(s.project, page)
	if err != nil {
		writeError(w, err)
		return
	}
	attach(w, "text/html; charset=utf-8", page, data)
}

func (s *Server) exportPNG(w http.ResponseWriter, r *http.Request) {
	page := r.URL.Query().Get("page")
	requested, err := strconv.Atoi(cmp.Or(r.URL.Query().Get("width"), "0"))
	if err != nil {
		writeError(w, render.ErrWidth)
		return
	}
	png, _, err := export.PNG(r.Context(), s.project, s.renderer, export.Shot{Page: page, Width: requested, MaxHeight: exportHeight, Timeout: exportTimeout})
	if err != nil {
		writeError(w, err)
		return
	}
	attach(w, "image/png", strings.TrimSuffix(page, ".html")+".png", png)
}

func attach(w http.ResponseWriter, contentType, filename string, data []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.Write(data)
}
