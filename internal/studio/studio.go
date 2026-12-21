// Package studio 는 v3 화면과 프로젝트 파일을 HTTP 로 준다. 요청 해석과 응답만 한다.
package studio

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"hunsu/internal/server"
	"hunsu/internal/workspace"
)

// New 는 hosts 에 있는 호스트 이름으로 온 요청만 받는다. /healthz 만 예외다. kubelet 의 probe 는 파드 IP 를 Host 로 보낸다.
func New(ws *workspace.Workspace, ui fs.FS, hosts []string) http.Handler {
	guarded := http.NewServeMux()
	guarded.Handle("GET /", http.FileServerFS(ui))
	guarded.HandleFunc("GET /api/index", func(w http.ResponseWriter, r *http.Request) { index(ws, w) })
	guarded.HandleFunc("GET /project/{path...}", func(w http.ResponseWriter, r *http.Request) { file(ws, w, r.PathValue("path")) })

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("ok\n"))
	})
	mux.Handle("/", server.HostPolicy(hosts).Guard(guarded))
	return mux
}

// 원본은 서버가 갖고 곧 편집이 들어오므로 브라우저가 프로젝트 파일을 캐시하지 않게 한다.
func noStore(w http.ResponseWriter) { w.Header().Set("Cache-Control", "no-store") }

func index(ws *workspace.Workspace, w http.ResponseWriter) {
	idx, err := ws.Index()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	noStore(w)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(idx)
}

// 프로젝트의 HTML 은 글로 준다. 주소를 직접 열어도 브라우저가 문서로 실행하지 않는다. 화면은 fetch 로 읽는다.
func file(ws *workspace.Workspace, w http.ResponseWriter, path string) {
	f, err := workspace.ParsePath(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data, err := ws.Read(f)
	if err != nil {
		http.Error(w, err.Error(), status(err))
		return
	}
	noStore(w)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write(data)
}

func status(err error) int {
	switch {
	case errors.Is(err, workspace.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, workspace.ErrUnreadable):
		return http.StatusForbidden
	}
	return http.StatusInternalServerError
}
