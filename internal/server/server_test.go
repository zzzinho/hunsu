package server_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"hunsu/internal/chat"
	"hunsu/internal/llm"
	"hunsu/internal/project"
	"hunsu/internal/project/projecttest"
	"hunsu/internal/server"
	"hunsu/internal/ui"
)

type startProvider struct{}

func (startProvider) Status(context.Context) llm.Status { return llm.Status{Ready: true} }

func (startProvider) Name() string { return "start" }

func (startProvider) Models() []llm.Model { return []llm.Model{{ID: "fast", Label: "빠름"}} }

func (startProvider) Run(_ context.Context, _ llm.Request, emit func(llm.Event)) error {
	emit(llm.Event{Kind: llm.Started})
	return nil
}

type fakeRenderer struct{}

func (fakeRenderer) Screenshot(_ context.Context, page string, width, _ int) ([]byte, error) {
	return fmt.Appendf(nil, "png:%s@%d", page, width), nil
}

func newServer(t *testing.T) (http.Handler, string, *ui.Hub) {
	t.Helper()
	return newServerWith(t, fakeRenderer{})
}

func newServerWith(t *testing.T, renderer server.Renderer) (http.Handler, string, *ui.Hub) {
	t.Helper()
	p, dir := projecttest.New(t, map[string]string{"page.html": "page.html", "index.html": "index", "notes.txt": "notes.txt", "assets/logo.png": "logo", ".hunsu/note": "secret"})
	svc, err := chat.New(p, startProvider{}, chat.Options{})
	if err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{"index.html": {Data: []byte("<title>hunsu</title>")}}
	hub := ui.NewHub()
	return server.New(p, svc, hub, web, 10*time.Millisecond, renderer), dir, hub
}

func TestServer_API(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		target     string
		body       string
		wantStatus int
		wantBody   string
		wantHeader string
	}{
		{"UI 를 준다", "GET", "/", "", 200, "<title>hunsu", ""},
		{"파일 목록을 JSON 으로 준다", "GET", "/api/files", "", 200, `"pages":["index.html","page.html"]`, ""},
		{"파일 내용을 그 내용의 태그와 함께 준다", "GET", "/api/file?path=page.html", "", 200, "page.html", "ETag: " + etag("page.html")},
		{"파일을 저장하고 새 내용의 태그를 준다", "PUT", "/api/file?path=page.html", "saved", 204, "", "ETag: " + etag("saved")},
		{"템플릿으로 새 파일을 만든다", "POST", "/api/file?path=new.html", "", 201, "", ""},
		{"편집 대상이 아닌 파일은 거부한다", "GET", "/api/file?path=notes.txt", "", 403, "", ""},
		{"없는 파일은 없다고 알린다", "GET", "/api/file?path=none.html", "", 404, "", ""},
		{"오류는 화면이 번역할 코드와 함께 JSON 으로 알린다", "POST", "/api/undo", "", 409, `{"code":"nothing-to-undo","message":"nothing to undo"}`, "Content-Type: application/json"},
		{"이미 있는 파일은 새로 만들지 않는다", "POST", "/api/file?path=page.html", "", 409, "", ""},
		{"에셋을 올린다", "POST", "/api/assets?name=new.png", "png", 201, "", ""},
		{"이미지·폰트가 아닌 에셋은 거부한다", "POST", "/api/assets?name=a.js", "js", 415, "", ""},
		{"10MB 를 넘는 에셋은 거부한다", "POST", "/api/assets?name=big.png", strings.Repeat("x", project.MaxAssetSize+1), 413, "", ""},
		{"디자인 폴더를 ZIP 으로 내보낸다", "GET", "/api/export/zip", "", 200, "page.html", "Content-Type: application/zip"},
		{"페이지를 파일 하나짜리 HTML 로 내보낸다", "GET", "/api/export/html?page=page.html", "", 200, "page.html", "Content-Disposition: attachment; filename=page.html"},
		{"페이지가 아닌 파일은 HTML 로 내보내지 않는다", "GET", "/api/export/html?page=notes.txt", "", 404, "", ""},
		{"버전 목록을 최신부터 준다", "GET", "/api/versions", "", 200, "[]", ""},
		{"지금 상태를 버전으로 남긴다", "POST", "/api/versions?page=page.html", "", 200, `{"saved":true}`, ""},
		{"없는 버전으로는 복원하지 않는다", "POST", "/api/versions/restore?id=9", "", 404, "", ""},
		{"버전 번호가 숫자가 아니면 거부한다", "POST", "/api/versions/restore?id=x", "", 400, "", ""},
		{"썸네일이 없으면 없다고 알린다", "GET", "/api/versions/thumb?id=1", "", 404, "", ""},
		{"비교안을 만들며 안 번호가 붙은 진행 이벤트를 스트림으로 보낸다", "POST", "/api/chat/variants", `{"prompt":"고쳐","count":2}`, 200, `"variant":1`, "Content-Type: text/event-stream"},
		{"비교안 개수가 맞지 않으면 거부한다", "POST", "/api/chat/variants", `{"prompt":"고쳐","count":5}`, 400, "", ""},
		{"고를 비교안 목록을 준다", "GET", "/api/variants", "", 200, "[]", ""},
		{"고를 비교안이 없으면 고르지 않는다", "POST", "/api/variants/choose?id=1", "", 409, "", ""},
		{"비교안을 버린다", "POST", "/api/variants/discard", "", 204, "", ""},
		{"없는 안의 파일은 없다고 알린다", "GET", "/variant/1/page.html", "", 404, "", ""},
		{"렌더용 디자인 파일은 캐시 없이 준다", "GET", "/p/page.html", "", 200, "page.html", "Cache-Control: no-store"},
		{"index.html 도 다른 주소로 돌리지 않고 그대로 준다", "GET", "/p/index.html", "", 200, "index", ""},
		{"렌더용으로 hunsu 의 상태 폴더는 주지 않는다", "GET", "/p/.hunsu/note", "", 404, "", ""},
		{"렌더용으로 디자인 파일이 아닌 파일은 주지 않는다", "GET", "/p/notes.txt", "", 404, "", ""},
		{"렌더용으로 폴더 목록은 주지 않는다", "GET", "/p/", "", 404, "", ""},
		{"채팅 요청의 진행 이벤트를 스트림으로 보낸다", "POST", "/api/chat", `{"prompt":"고쳐"}`, 200, `data: {"kind":"start"}`, "Content-Type: text/event-stream"},
		{"빈 채팅 요청은 거부한다", "POST", "/api/chat", `{"prompt":""}`, 400, "", ""},
		{"되돌릴 것이 없으면 거부한다", "POST", "/api/undo", "", 409, "", ""},
		{"새 대화를 시작한다", "POST", "/api/chat/reset", "", 204, "", ""},
		{"provider 의 이름과 지금 쓸 수 있는지를 준다", "GET", "/api/status", "", 200, `{"provider":"start","ready":true}`, ""},
		{"provider 가 고를 수 있게 한 모델 목록을 준다", "GET", "/api/models", "", 200, `[{"id":"fast","label":"빠름"}]`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _, _ := newServer(t)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.target, strings.NewReader(tt.body)))
			key, value, _ := strings.Cut(tt.wantHeader, ": ")
			if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantBody) || rec.Header().Get(key) != value {
				t.Errorf("%s %s = %d %q %v; want %d, %q 포함, %q",
					tt.method, tt.target, rec.Code, rec.Body, rec.Header(), tt.wantStatus, tt.wantBody, tt.wantHeader)
			}
		})
	}
}

func TestServer_WriteIfMatch(t *testing.T) {
	tests := []struct {
		name       string
		ifMatch    string
		wantStatus int
	}{
		{"읽을 때 받은 태그를 보내면 저장한다", etag("page.html"), 204},
		{"읽은 뒤로 파일이 바뀌었으면 저장하지 않는다", etag("old"), 412},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _, _ := newServer(t)
			req := httptest.NewRequest("PUT", "/api/file?path=page.html", strings.NewReader("saved"))
			req.Header.Set("If-Match", tt.ifMatch)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("If-Match %s 로 저장 = %d %q; want %d", tt.ifMatch, rec.Code, rec.Body, tt.wantStatus)
			}
		})
	}
}

func etag(content string) string { return `"` + project.Tag([]byte(content)) + `"` }

func TestServer_ExportPNG(t *testing.T) {
	tests := []struct {
		name       string
		renderer   server.Renderer
		target     string
		wantStatus int
		wantBody   string
	}{
		{"페이지를 고른 너비로 렌더해 PNG 로 내보낸다", fakeRenderer{}, "/api/export/png?page=page.html&width=390", 200, "png:page.html@390"},
		{"너비를 정하지 않으면 기본 너비로 내보낸다", fakeRenderer{}, "/api/export/png?page=page.html", 200, "png:page.html@1280"},
		{"너비가 숫자가 아니면 기본 너비로 바꾸지 않고 거부한다", fakeRenderer{}, "/api/export/png?page=page.html&width=abc", 400, `"code":"width"`},
		{"페이지가 아니면 PNG 로 내보내지 않는다", fakeRenderer{}, "/api/export/png?page=notes.txt", 404, ""},
		{"Chrome 이 없으면 PNG 로 내보내지 않고 이유를 알린다", nil, "/api/export/png?page=page.html", 501, "Chrome"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _, _ := newServerWith(t, tt.renderer)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("GET", tt.target, nil))
			if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("GET %s = %d %q; want %d, %q 포함", tt.target, rec.Code, rec.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}

func TestServer_VariantFiles(t *testing.T) {
	tests := []struct {
		name     string
		target   string
		wantBody string
	}{
		{"안의 파일을 준다", "/variant/1/page.html", "page.html"},
		{"안에 없는 에셋은 디자인 폴더에서 준다", "/variant/2/assets/logo.png", "logo"},
		{"안의 index.html 을 준다", "/variant/1/index.html", "index"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _, _ := newServer(t)
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/chat/variants", strings.NewReader(`{"prompt":"고쳐","count":2}`)))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("GET", tt.target, nil))
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("GET %s = %d %q; want 200, %q 포함", tt.target, rec.Code, rec.Body, tt.wantBody)
			}
		})
	}
}

func TestServer_Events(t *testing.T) {
	tests := []struct {
		name  string
		write string
		want  string
	}{
		{"감시 중인 파일이 바뀌면 그 경로를 보낸다", "page.html", "change: page.html"},
		{"페이지가 새로 생기면 파일 목록이 바뀌었다고 알린다", "new.html", "list: files"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, dir, _ := newServer(t)
			srv := httptest.NewServer(h)
			defer srv.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/events?path=page.html", nil)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if err := os.WriteFile(filepath.Join(dir, tt.write), []byte("changed"), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := firstEvent(res.Body); got != tt.want {
				t.Errorf("첫 이벤트 = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestServer_UIState(t *testing.T) {
	tests := []struct {
		name       string
		origin     string
		body       string
		wantStatus int
		wantPage   string
		wantBody   string
	}{
		{"hunsu 화면이 알린 화면 상태를 기억한다", "http://example.com", `{"page":"a.html"}`, 204, "a.html", ""},
		{"다른 웹사이트가 보낸 화면 상태는 거부한다", "http://evil.test", `{"page":"a.html"}`, 403, "", ""},
		{"출처가 없는 요청도 거부한다", "", `{"page":"a.html"}`, 403, "", ""},
		{"화면 상태를 읽을 수 없으면 코드와 함께 거부한다", "http://example.com", `{`, 400, "", `"code":"bad-json"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _, hub := newServer(t)
			req := httptest.NewRequest("POST", "/api/ui", strings.NewReader(tt.body))
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus || hub.Current().Page != tt.wantPage || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("상태 = %d %q, 기억한 페이지 = %q; want %d, %q 포함, %q", rec.Code, rec.Body, hub.Current().Page, tt.wantStatus, tt.wantBody, tt.wantPage)
			}
		})
	}
}

func TestServer_UICommands(t *testing.T) {
	tests := []struct {
		name    string
		command ui.Command
		want    string
	}{
		{"서버의 명령을 파일 변경 알림과 같은 연결로 브라우저에 보낸다", ui.Command{Kind: ui.Open, Page: "a.html"}, `command: {"kind":"open","page":"a.html"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _, hub := newServer(t)
			srv := httptest.NewServer(h)
			defer srv.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/events", nil)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			hub.Send(tt.command)
			if got := firstEvent(res.Body); got != tt.want {
				t.Errorf("첫 명령 = %q, want %q", got, tt.want)
			}
		})
	}
}

// firstEvent 는 SSE 의 첫 이벤트를 "이름: 데이터" 로 돌려준다.
func firstEvent(body io.Reader) string {
	scanner := bufio.NewScanner(body)
	var name string
	for scanner.Scan() {
		line := scanner.Text()
		if event, ok := strings.CutPrefix(line, "event: "); ok {
			name = event
		}
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			return name + ": " + data
		}
	}
	return ""
}
