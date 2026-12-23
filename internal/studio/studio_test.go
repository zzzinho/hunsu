package studio_test

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"hunsu/internal/changes"
	"hunsu/internal/screen"
	"hunsu/internal/studio"
	"hunsu/internal/workspace"
)

type response struct {
	Status       int
	ContentType  string
	CacheControl string
	Body         string
}

func TestHandler(t *testing.T) {
	const plain = "text/plain; charset=utf-8"
	tests := []struct {
		name string
		path string
		host string
		want response
	}{
		{"화면을 준다", "/", "127.0.0.1:7790", response{200, "text/html; charset=utf-8", "", "<p>화면</p>"}},
		{"화면의 테스트 파일은 주지 않는다", "/canvas.test.mjs", "127.0.0.1:7790", response{404, plain, "", "404 page not found\n"}},
		{"프로젝트 파일 목록을 JSON 으로 준다", "/api/index", "127.0.0.1:7790", response{200, "application/json", "no-store",
			`{"instructions":true,"tokens":true,"components":["app-button"],"frames":["home"],"seq":0}` + "\n"}},
		{"지침 문서의 원문을 준다", "/project/INSTRUCTIONS.md", "127.0.0.1:7790", response{200, plain, "no-store", "# 지침"}},
		{"토큰 파일의 원문을 준다", "/project/tokens.css", "127.0.0.1:7790", response{200, plain, "no-store", ":root{}"}},
		{"컴포넌트 HTML 은 실행되지 않게 글로 준다", "/project/components/app-button.html", "127.0.0.1:7790", response{200, plain, "no-store", "<template>버튼</template>"}},
		{"프레임 HTML 도 글로 준다", "/project/frames/home.html", "127.0.0.1:7790", response{200, plain, "no-store", "<hunsu-frame></hunsu-frame>"}},
		{"없는 프로젝트 파일은 404 다", "/project/frames/none.html", "127.0.0.1:7790", response{404, plain, "", "project file not found\n"}},
		{"읽지 않는 프로젝트 파일(심볼릭 링크)은 403 이다", "/project/frames/leak.html", "127.0.0.1:7790", response{403, plain, "", "project file unreadable\n"}},
		{"규칙에 맞지 않는 이름은 400 이다", "/project/components/card.html", "127.0.0.1:7790", response{400, plain, "", "not a project file name\n"}},
		{"화면과 API 는 접근 제한을 거친다", "/api/index", "evil.test", response{403, plain, "", "unknown host\n"}},
		{"상태 확인은 접근 제한을 거치지 않는다", "/healthz", "10.0.0.7:7790", response{200, plain, "", "ok\n"}},
	}
	h := studio.New(open(t))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			req.Host = tt.host
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			body, _ := io.ReadAll(rec.Body)
			got := response{rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Cache-Control"), string(body)}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GET %s Host=%s = %+v, want %+v", tt.path, tt.host, got, tt.want)
			}
			if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self';") || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("모든 응답은 프로젝트의 스크립트를 막는 CSP 와 nosniff 를 단다: GET %s = %v", tt.path, rec.Header())
			}
		})
	}
}

func TestHandler_문서마다_안에_띄울_수_있는_것(t *testing.T) {
	type policy struct{ FrameAncestors, FrameSrc, ObjectSrc string }
	tests := []struct {
		name string
		path string
		want policy
	}{
		{"도구 화면은 어떤 문서 안에도 뜨지 않고 렌더러만 띄운다", "/", policy{"'none'", "'self'", "'none'"}},
		{"렌더러는 도구 화면 안에서만 뜨고 다른 문서를 띄우지 못한다", "/frame.html", policy{"'self'", "'none'", "'none'"}},
		{"나머지 응답은 어떤 문서 안에도 뜨지 않는다", "/project/frames/home.html", policy{"'none'", "'self'", "'none'"}},
	}
	h := studio.New(open(t))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			req.Host = "127.0.0.1:7790"
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			directives := map[string]string{}
			for _, d := range strings.Split(rec.Header().Get("Content-Security-Policy"), ";") {
				name, value, _ := strings.Cut(strings.TrimSpace(d), " ")
				directives[name] = value
			}
			if got := (policy{directives["frame-ancestors"], directives["frame-src"], directives["object-src"]}); got != tt.want {
				t.Errorf("GET %s 의 CSP = %+v, want %+v", tt.path, got, tt.want)
			}
		})
	}
}

func open(t *testing.T) studio.Options {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"INSTRUCTIONS.md":            "# 지침",
		"tokens.css":                 ":root{}",
		"components/app-button.html": "<template>버튼</template>",
		"frames/home.html":           "<hunsu-frame></hunsu-frame>",
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(t.TempDir(), "secret.html")
	if err := os.WriteFile(outside, []byte("비밀"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "frames", "leak.html")); err != nil {
		t.Fatal(err)
	}
	w, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	s := screen.New()
	log, err := changes.Open(w, s.Changed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	return studio.Options{Workspace: w, Changes: log, Screen: s, Hosts: []string{"127.0.0.1", "localhost"}, UI: fstest.MapFS{
		"index.html":      {Data: []byte("<p>화면</p>")},
		"canvas.test.mjs": {Data: []byte("test('…')")},
	}}
}
