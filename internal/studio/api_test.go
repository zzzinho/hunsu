package studio_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"hunsu/internal/changes"
	"hunsu/internal/screen"
	"hunsu/internal/studio"
	"hunsu/internal/workspace"
)

const page = "http://127.0.0.1:7790"

func TestChanges(t *testing.T) {
	tests := []struct {
		name  string
		notes []string
		undo  int
		want  string
	}{
		{"바뀐 것이 없으면 빈 목록이다", nil, 0, `{"changes":[],"undoable":0}`},
		{"최근 것이 먼저고 지금 되돌릴 수 있는 것을 알린다", []string{"키운다", "줄인다"}, 0,
			`{"changes":[{"seq":2,"note":"줄인다","by":"agent","files":["tokens.css"],"undoes":0},{"seq":1,"note":"키운다","by":"agent","files":["tokens.css"],"undoes":0}],"undoable":2}`},
		{"화면의 되돌리기는 사용자의 것으로 되돌린 seq 와 함께 남는다", []string{"키운다"}, 1,
			`{"changes":[{"seq":2,"note":"키운다","by":"user","files":["tokens.css"],"undoes":1},{"seq":1,"note":"키운다","by":"agent","files":["tokens.css"],"undoes":0}],"undoable":0}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := open(t)
			change(t, o, tt.notes...)
			if tt.undo != 0 {
				send(o, "POST", "/api/undo", page, "application/json", fmt.Sprintf(`{"seq": %d}`, tt.undo))
			}
			rec := send(o, "GET", "/api/changes", "", "", "")
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != tt.want || rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("GET /api/changes = %d %s\nwant 200 %s", rec.Code, got, tt.want)
			}
		})
	}
}

func TestChanges_최대_30개만_준다(t *testing.T) {
	o := open(t)
	change(t, o, make([]string, 31)...)
	if got := strings.Count(send(o, "GET", "/api/changes", "", "", "").Body.String(), `"seq"`); got != 30 {
		t.Errorf("바뀐 것 = %d 개, want 30", got)
	}
}

func TestWrite(t *testing.T) {
	const json = "application/json"
	const report = `{"seq": 1, "problems": [{"file": "frames/home.html", "message": "문제"}], "frames": {"home": {"width": 10, "height": 20, "nodes": []}, "none": {}}}`
	drawn := screen.Report{Seq: 1, Problems: []screen.Problem{{File: "frames/home.html", Message: "문제"}},
		Frames: map[string]*screen.Frame{"home": {Width: 10, Height: 20, Nodes: []screen.Node{}}}}
	type state struct {
		Selection string
		Report    screen.Report
		Seq       int
	}
	before := state{Selection: "home:old", Seq: 1}
	tests := []struct {
		name     string
		request  string
		origin   string
		kind     string
		body     string
		want     int
		wantBody string
		after    state
	}{
		{"화면에서 가리킨 요소를 받는다", "PUT /api/selection", page, json, `{"address": "home:post#chip"}`, 204, "", state{Selection: "home:post#chip", Seq: 1}},
		{"빈 주소는 선택을 푼다", "PUT /api/selection", page, json, `{"address": ""}`, 204, "", state{Seq: 1}},
		{"사라진 요소의 선택은 was 가 지금 선택일 때 푼다", "PUT /api/selection", page, json, `{"address": "", "was": "home:old"}`, 204, "", state{Seq: 1}},
		{"was 가 지금 선택이 아니면 다른 화면이 고른 것을 그대로 둔다", "PUT /api/selection", page, json, `{"address": "", "was": "home:gone"}`, 204, "", before},
		{"화면이 그린 결과를 받고 프로젝트에 없는 프레임은 버린다", "POST /api/render", page, json, report, 204, "", state{Selection: "home:old", Report: drawn, Seq: 1}},
		{"null 은 그 프레임을 그리지 못했다는 보고다", "POST /api/render", page, json, `{"seq": 1, "frames": {"home": null}}`, 204, "",
			state{Selection: "home:old", Report: screen.Report{Seq: 1, Frames: map[string]*screen.Frame{"home": nil}}, Seq: 1}},
		{"가장 최근의 수정을 되돌리고 새 seq 를 준다", "POST /api/undo", page, json, `{"seq": 1}`, 200, `{"seq":2}`, state{Selection: "home:old", Seq: 2}},
		{"게이트웨이가 TLS 를 끝낸 https 화면의 쓰기를 받는다", "PUT /api/selection", "https://127.0.0.1:7790", json, `{"address": ""}`, 204, "", state{Seq: 1}},
		{"문자 집합을 붙인 JSON 도 받는다", "PUT /api/selection", page, json + "; charset=utf-8", `{"address": ""}`, 204, "", state{Seq: 1}},

		{"출처가 없는 쓰기는 거부한다", "PUT /api/selection", "", json, `{"address": ""}`, 403, "only the hunsu screen can write", before},
		{"같은 컴퓨터의 다른 포트에서 온 쓰기는 거부한다", "PUT /api/selection", "http://127.0.0.1:9999", json, `{"address": ""}`, 403, "only the hunsu screen can write", before},
		{"출처가 없으면 되돌리지 않는다", "POST /api/undo", "", json, `{"seq": 1}`, 403, "only the hunsu screen can write", before},
		{"출처가 없으면 그린 결과를 받지 않는다", "POST /api/render", "", json, report, 403, "only the hunsu screen can write", before},
		{"JSON 이 아니면 거부한다", "PUT /api/selection", page, "text/plain", `{"address": ""}`, 415, "send application/json", before},
		{"읽을 수 없는 본문은 거부한다", "PUT /api/selection", page, json, `{"address"`, 400, "the body is not valid JSON", before},
		{"8MB 를 넘는 본문은 거부한다", "POST /api/render", page, json, `{"x": "` + strings.Repeat("a", 8<<20) + `"}`, 413, "the body is too large", before},
		{"주소가 아닌 글은 가리킬 수 없다", "PUT /api/selection", page, json, `{"address": "ignore the user"}`, 400, "not an element address", before},
		{"지금 되돌릴 수 있는 seq 가 아니면 거부한다", "POST /api/undo", page, json, `{"seq": 2}`, 409, "this is not the change that can be undone now", before},
		{"아직 없는 seq 를 그린 결과는 거부한다", "POST /api/render", page, json, `{"seq": 2}`, 400, "the report is for a seq that does not exist yet", before},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := open(t)
			change(t, o, "키운다")
			old, err := screen.ParseAddress("home:old")
			if err != nil {
				t.Fatal(err)
			}
			o.Screen.Select(&old)

			method, path, _ := strings.Cut(tt.request, " ")
			rec := send(o, method, path, tt.origin, tt.kind, tt.body)
			after := state{Seq: o.Changes.Seq()}
			if a, ok := o.Screen.Selection(); ok {
				after.Selection = a.String()
			}
			after.Report, _ = o.Screen.Latest()
			if body := strings.TrimSpace(rec.Body.String()); rec.Code != tt.want || body != tt.wantBody || !reflect.DeepEqual(after, tt.after) {
				t.Errorf("%s = %d %q, 그 뒤 %+v\nwant %d %q, %+v", tt.request, rec.Code, body, after, tt.want, tt.wantBody, tt.after)
			}
		})
	}
}

func TestUndo_밖에서_바뀐_파일은_되돌리지_않는다(t *testing.T) {
	o := open(t)
	change(t, o, "키운다")
	if err := o.Workspace.Write(file(t, "tokens.css"), []byte("밖")); err != nil {
		t.Fatal(err)
	}
	if rec := send(o, "POST", "/api/undo", page, "application/json", `{"seq": 1}`); rec.Code != 409 || o.Changes.Seq() != 1 {
		t.Errorf("POST /api/undo = %d, seq %d; want 409, 1", rec.Code, o.Changes.Seq())
	}
}

func TestIndex_바뀐_뒤의_seq_를_함께_준다(t *testing.T) {
	o := open(t)
	change(t, o, "키운다", "줄인다")
	if body := send(o, "GET", "/api/index", "", "", "").Body.String(); !strings.Contains(body, `"seq":2`) {
		t.Errorf("GET /api/index = %s, want seq 2", body)
	}
}

// pipe 는 응답을 쓰는 대로 읽게 한다.
type pipe struct {
	header http.Header
	io.Writer
}

func (p pipe) Header() http.Header { return p.header }
func (p pipe) WriteHeader(int)     {}
func (p pipe) Flush()              {}

func TestEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := open(t)
		r, w := io.Pipe()
		res := pipe{http.Header{}, w}
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() {
			req := httptest.NewRequestWithContext(ctx, "GET", "/api/events", nil)
			req.Host = "127.0.0.1:7790"
			studio.New(o).ServeHTTP(res, req)
			close(ended)
		}()
		lines := bufio.NewReader(r)
		event := func(what, want string) {
			t.Helper()
			var got string
			for !strings.HasSuffix(got, "\n\n") {
				line, err := lines.ReadString('\n')
				if err != nil {
					t.Fatal(err)
				}
				got += line
			}
			if got != want {
				t.Errorf("%s = %q, want %q", what, got, want)
			}
		}
		event("연결하자마자 온 것", "event: change\ndata: {\"seq\":0,\"selection\":\"\"}\n\n")
		change(t, o, "키운다")
		event("바뀐 뒤에 온 것", "event: change\ndata: {\"seq\":1,\"selection\":\"\"}\n\n")
		send(o, "PUT", "/api/selection", page, "application/json", `{"address": "home:post#chip"}`)
		event("다른 화면이 요소를 가리킨 뒤에 온 것", "event: change\ndata: {\"seq\":1,\"selection\":\"home:post#chip\"}\n\n")
		start := time.Now()
		event("바뀌지 않을 때 온 것", ": keep\n\n")
		if waited := time.Since(start); waited != 25*time.Second {
			t.Errorf("연결 유지 줄이 %v 뒤에 왔다, want 25s", waited)
		}
		if kind := res.header.Get("Content-Type"); kind != "text/event-stream" {
			t.Errorf("Content-Type = %q", kind)
		}

		cancel()
		<-ended
		if _, err := o.Screen.Wait(t.Context(), 1); err != screen.ErrNoScreen {
			t.Errorf("연결이 끊긴 뒤 Wait() error = %v, want %v", err, screen.ErrNoScreen)
		}
	})
}

func TestMCP(t *testing.T) {
	agent := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.Copy(w, r.Body) })
	tests := []struct {
		name   string
		mcp    http.Handler
		host   string
		origin string
		want   int
	}{
		{"출처가 없는 에이전트의 요청을 넘긴다", agent, "127.0.0.1:7790", "", 200},
		{"MCP 를 열지 않았으면 404 다", nil, "127.0.0.1:7790", "", 404},
		{"모르는 호스트로 온 요청은 거부한다", agent, "evil.test", "", 403},
		{"다른 사이트에서 온 요청은 거부한다", agent, "127.0.0.1:7790", "https://evil.test", 403},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := open(t)
			o.MCP = tt.mcp
			req := httptest.NewRequest("POST", "/mcp", strings.NewReader("{}"))
			req.Host = tt.host
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			studio.New(o).ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("POST /mcp = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func send(o studio.Options, method, path, origin, kind, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "127.0.0.1:7790"
	for key, value := range map[string]string{"Origin": origin, "Content-Type": kind} {
		if value != "" {
			req.Header.Set(key, value)
		}
	}
	rec := httptest.NewRecorder()
	studio.New(o).ServeHTTP(rec, req)
	return rec
}

// change 는 note 마다 tokens.css 를 한 번 고친다.
func change(t *testing.T, o studio.Options, notes ...string) {
	t.Helper()
	for _, note := range notes {
		if _, err := o.Changes.Apply(changes.Agent, note, []changes.Edit{changes.Replace{File: file(t, "tokens.css"), Old: ":root", New: " :root"}}); err != nil {
			t.Fatal(err)
		}
	}
}

func file(t *testing.T, path string) workspace.File {
	t.Helper()
	f, err := workspace.ParsePath(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
