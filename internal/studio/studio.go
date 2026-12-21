// Package studio 는 v3 화면과 프로젝트 파일을 HTTP 로 준다. 요청 해석과 응답만 한다.
package studio

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"hunsu/internal/server"
	"hunsu/internal/workspace"
)

// contentSecurityPolicy 는 프로젝트 파일을 믿을 수 없는 입력으로 다룬다. LLM 과 외부 에이전트가 쓴 HTML 이 도구의 출처로
// 스크립트를 돌리거나(인라인 스크립트·핸들러, javascript: 주소) 밖으로 요청하지 못하게 한다. 프로젝트의 <style> 과 style 속성은
// 디자인이라 받는다.
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"font-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"

// New 는 hosts 에 있는 호스트 이름으로 온 요청만 받는다. /healthz 만 예외다. kubelet 의 probe 는 파드 IP 를 Host 로 보낸다.
func New(ws *workspace.Workspace, ui fs.FS, hosts []string) http.Handler {
	guarded := http.NewServeMux()
	guarded.Handle("GET /", screen(ui))
	guarded.HandleFunc("GET /api/index", func(w http.ResponseWriter, r *http.Request) { index(ws, w) })
	guarded.HandleFunc("GET /project/{path...}", func(w http.ResponseWriter, r *http.Request) { file(ws, w, r.PathValue("path")) })

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("ok\n"))
	})
	mux.Handle("/", server.HostPolicy(hosts).Guard(guarded))
	return secure(mux)
}

// nosniff 는 text/plain 으로 준 프로젝트 파일을 <script src> 나 스타일시트로 쓰지 못하게 한다.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// 화면의 테스트 파일은 embed 에 함께 들어온다.
func screen(ui fs.FS) http.Handler {
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".test.mjs") {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
}

// 원본은 서버가 갖고 곧 편집이 들어오므로 브라우저가 프로젝트 파일을 캐시하지 않게 한다.
func noStore(w http.ResponseWriter) { w.Header().Set("Cache-Control", "no-store") }

func index(ws *workspace.Workspace, w http.ResponseWriter) {
	idx, err := ws.Index()
	if err != nil {
		fail(w, err)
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
	} {
		if errors.Is(err, e.err) {
			http.Error(w, e.err.Error(), e.status)
			return
		}
	}
	log.Printf("studio: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}
