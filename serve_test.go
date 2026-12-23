package main

import (
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"hunsu/internal/workspace"
)

func TestParseServeArgs(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		want       serveOptions
		wantErr    error
		wantOutput string
	}{
		{"폴더만 주면 127.0.0.1:7790 에서 로컬 호스트 이름만 받는다", []string{"koko"}, serveOptions{dir: "koko", addr: "127.0.0.1:7790", hosts: []string{"127.0.0.1", "localhost"}}, nil, ""},
		{"주소를 바꾼다", []string{"-addr", ":7790", "koko"}, serveOptions{dir: "koko", addr: ":7790", hosts: []string{"127.0.0.1", "localhost"}}, nil, ""},
		{"-host 를 여러 번 주면 준 이름만 받는다", []string{"-host", "hunsu.home.test", "-host", "localhost", "koko"}, serveOptions{dir: "koko", addr: "127.0.0.1:7790", hosts: []string{"hunsu.home.test", "localhost"}}, nil, ""},
		{"폴더가 없으면 거부한다", []string{"-addr", ":7790"}, serveOptions{}, errServeFolder, "Usage: hunsu serve"},
		{"폴더를 둘 이상 주면 거부한다", []string{"a", "b"}, serveOptions{}, errServeFolder, "Usage: hunsu serve"},
		{"도움말을 보인다", []string{"-h"}, serveOptions{}, flag.ErrHelp, "Usage: hunsu serve"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			got, err := parseServeArgs(tt.args, &out)
			if !errors.Is(err, tt.wantErr) || !reflect.DeepEqual(got, tt.want) || !strings.Contains(out.String(), tt.wantOutput) {
				t.Errorf("parseServeArgs(%q) = %+v, %v, 출력 %q; want %+v, %v, %q 포함", tt.args, got, err, out.String(), tt.want, tt.wantErr, tt.wantOutput)
			}
		})
	}
}

func TestServeHandler(t *testing.T) {
	const apply = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"apply","arguments":{"note":"만든다","edits":[{"path":"tokens.css","content":":root{}"}]}}}`
	const guide = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"guide"}}`
	tests := []struct {
		name          string
		token         string
		authorization string
		body          string
		want          int
		wantBody      string
		wantSeq       int
	}{
		{"토큰을 가진 에이전트가 프로젝트를 고친다", "비밀", "Bearer 비밀", apply, 200, "Applied as seq 1.", 1},
		{"guide 는 렌더러의 기본 CSS 를 담는다", "비밀", "Bearer 비밀", guide, 200, "hunsu-frame { display: flex;", 0},
		{"토큰이 다르면 거부한다", "비밀", "Bearer 다른 것", apply, 401, "", 0},
		{"토큰 없이 띄우면 MCP 를 열지 않는다", "", "Bearer ", apply, 404, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws, err := workspace.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer ws.Close()
			h, stop, err := serveHandler(ws, defaultHosts, tt.token)
			if err != nil {
				t.Fatal(err)
			}
			rec := request(h, "POST", "/mcp", tt.authorization, tt.body)
			stop()
			if rec.Code != tt.want || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("POST /mcp = %d %s, want %d %q 포함", rec.Code, rec.Body, tt.want, tt.wantBody)
			}

			again, stop, err := serveHandler(ws, defaultHosts, tt.token)
			if err != nil {
				t.Fatal(err)
			}
			defer stop()
			seq := fmt.Sprintf(`"seq":%d`, tt.wantSeq)
			if body := request(again, "GET", "/api/index", "", "").Body.String(); !strings.Contains(body, seq) {
				t.Errorf("다시 띄운 뒤 GET /api/index = %s, want %s 포함", body, seq)
			}
			if rec := request(again, "POST", "/api/render", "", "{"+seq+"}"); rec.Code != http.StatusNoContent {
				t.Errorf("다시 띄운 뒤 지금 seq 를 그린 결과를 받지 않는다: POST /api/render = %d %s", rec.Code, rec.Body)
			}
		})
	}
}

func request(h http.Handler, method, path, authorization, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "localhost"
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Origin", "http://localhost")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
