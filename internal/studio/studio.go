// Package studio 는 v3 화면과 프로젝트 파일을 HTTP 로 준다. 요청 해석과 응답만 한다.
package studio

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"hunsu/internal/changes"
	"hunsu/internal/screen"
	"hunsu/internal/server"
	"hunsu/internal/workspace"
)

// contentSecurityPolicy 는 프로젝트 파일을 믿을 수 없는 입력으로 다룬다. LLM 과 외부 에이전트가 쓴 HTML 이 도구의 출처로
// 스크립트를 돌리거나(인라인 스크립트·핸들러, javascript: 주소) 밖으로 요청하지 못하게 한다. 프로젝트의 <style> 과 style 속성은
// 디자인이라 받는다.
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"font-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'none'; "

// 프로젝트의 HTML 은 렌더러 문서 안에 그려진다. 그 안에 도구 화면이 뜨면 사용자의 클릭과 화면의 권한을 가로챌 수 있어,
// 도구 화면은 어디에도 뜨지 않고 렌더러는 다른 문서를 띄우지 못한다.
const (
	rendererPath    = "/frame.html"
	rendererFraming = "frame-src 'none'; frame-ancestors 'self'"
	defaultFraming  = "frame-src 'self'; frame-ancestors 'none'"
)

// Options 의 Hosts 는 받을 호스트 이름이다. MCP 가 nil 이면 /mcp 는 404 다.
type Options struct {
	Workspace *workspace.Workspace
	Changes   *changes.Log
	Screen    *screen.Screen
	UI        fs.FS
	Hosts     []string
	MCP       http.Handler
}

// maxMCPBody 는 에이전트의 요청 하나의 크기다. 파일 여러 개를 통째로 고칠 만큼이다.
const maxMCPBody = 16 << 20

// New 는 Hosts 의 이름으로 온 요청만 받는다. /healthz 만 예외다. kubelet 의 probe 는 파드 IP 를 Host 로 보낸다.
func New(o Options) http.Handler {
	pages := http.NewServeMux()
	pages.Handle("GET /", page(o.UI))
	pages.HandleFunc("GET /api/index", func(w http.ResponseWriter, r *http.Request) { index(o, w) })
	pages.HandleFunc("GET /project/{path...}", func(w http.ResponseWriter, r *http.Request) { file(o.Workspace, w, r.PathValue("path")) })
	pages.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) { events(o.Screen, w, r) })
	pages.HandleFunc("GET /api/changes", func(w http.ResponseWriter, r *http.Request) { recent(o.Changes, w) })
	pages.Handle("POST /api/undo", write(func(w http.ResponseWriter, in undoRequest) { undo(o.Changes, w, in) }))
	pages.Handle("PUT /api/selection", write(func(w http.ResponseWriter, in selectRequest) { selection(o.Screen, w, in) }))
	pages.Handle("POST /api/render", write(func(w http.ResponseWriter, in screen.Report) { rendered(o, w, in) }))

	agent := http.NotFoundHandler()
	if o.MCP != nil {
		agent = http.MaxBytesHandler(o.MCP, maxMCPBody)
	}

	policy := server.HostPolicy(o.Hosts)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("ok\n"))
	})
	mux.Handle("/mcp", policy.Guard(agent))
	mux.Handle("/", policy.Guard(pages))
	return secure(mux)
}

// nosniff 는 text/plain 으로 준 프로젝트 파일을 <script src> 나 스타일시트로 쓰지 못하게 한다.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		framing := defaultFraming
		if r.URL.Path == rendererPath {
			framing = rendererFraming
		}
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy+framing)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// 화면의 테스트 파일은 embed 에 함께 들어온다.
func page(ui fs.FS) http.Handler {
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".test.mjs") {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
}

// 원본은 서버가 갖고 언제든 바뀌므로 브라우저가 프로젝트 파일을 캐시하지 않게 한다.
func noStore(w http.ResponseWriter) { w.Header().Set("Cache-Control", "no-store") }

// seq 를 파일 목록보다 먼저 읽는다. 그사이 바뀌면 화면이 가진 seq 가 오래된 것이 되어 알림을 받고 다시 읽는다.
func index(o Options, w http.ResponseWriter) {
	seq := o.Changes.Seq()
	files, err := o.Workspace.Index()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, struct {
		workspace.Index
		Seq int `json:"seq"`
	}{files, seq})
}

func writeJSON(w http.ResponseWriter, v any) {
	noStore(w)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// 프로젝트의 HTML 은 글로 준다. 주소를 직접 열어도 브라우저가 문서로 실행하지 않는다. 화면은 fetch 로 읽는다.
func file(ws *workspace.Workspace, w http.ResponseWriter, path string) {
	f, err := workspace.ParsePath(path)
	if err != nil {
		fail(w, err)
		return
	}
	data, err := ws.Read(f)
	if err != nil {
		fail(w, err)
		return
	}
	noStore(w)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write(data)
}

// fail 은 오류의 종류만 알리고 경로나 운영체제 오류 문구는 내보내지 않는다.
func fail(w http.ResponseWriter, err error) {
	for _, e := range []struct {
		err    error
		status int
	}{
		{workspace.ErrInvalidName, http.StatusBadRequest},
		{workspace.ErrNotFound, http.StatusNotFound},
		{workspace.ErrUnreadable, http.StatusForbidden},
		{screen.ErrInvalidAddress, http.StatusBadRequest},
		{screen.ErrFutureSeq, http.StatusBadRequest},
		{changes.ErrNotUndoable, http.StatusConflict},
		{changes.ErrDiverged, http.StatusConflict},
		{changes.ErrUnsettled, http.StatusInternalServerError},
	} {
		if errors.Is(err, e.err) {
			http.Error(w, e.err.Error(), e.status)
			return
		}
	}
	log.Printf("studio: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}
