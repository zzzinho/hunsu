package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hunsu/internal/server"
)

type fetchMeta struct{ site, mode, dest string }

func TestHostPolicy(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	link := fetchMeta{"cross-site", "navigate", "document"}
	tests := []struct {
		name   string
		method string
		path   string
		host   string
		origin string
		fetch  fetchMeta
		want   int
	}{
		{"허용한 호스트 이름으로 온 요청을 받는다", "GET", "/", "hunsu.home.test", "", fetchMeta{}, 200},
		{"허용한 호스트 이름은 포트가 붙어도 받는다", "GET", "/", "127.0.0.1:7790", "", fetchMeta{}, 200},
		{"허용하지 않은 호스트 이름은 거부한다 (DNS rebinding)", "GET", "/", "evil.test", "", fetchMeta{}, 403},
		{"파드 IP 처럼 목록에 없는 주소도 거부한다", "GET", "/", "10.0.0.7:7790", "", fetchMeta{}, 403},
		{"게이트웨이가 TLS 를 끝낸 https 화면의 요청을 받는다", "POST", "/", "hunsu.home.test", "https://hunsu.home.test", fetchMeta{site: "same-origin"}, 200},
		{"http 화면의 요청을 받는다", "POST", "/", "127.0.0.1:7790", "http://127.0.0.1:7790", fetchMeta{site: "same-origin"}, 200},
		{"다른 웹사이트에서 보낸 요청은 거부한다 (CSRF)", "POST", "/", "hunsu.home.test", "https://evil.test", fetchMeta{}, 403},
		{"출처를 감춘 요청(null)은 거부한다", "POST", "/", "hunsu.home.test", "null", fetchMeta{}, 403},
		{"http·https 가 아닌 출처는 거부한다", "POST", "/", "hunsu.home.test", "ftp://hunsu.home.test", fetchMeta{}, 403},
		{"다른 웹사이트가 출처 없이 불러 가는 요청은 거부한다 (<link>·<img>)", "GET", "/", "hunsu.home.test", "", fetchMeta{"cross-site", "no-cors", "image"}, 403},
		{"같은 사이트의 다른 페이지가 불러 가는 요청도 거부한다", "GET", "/", "hunsu.home.test", "", fetchMeta{"same-site", "cors", "empty"}, 403},
		{"주소창에 직접 연 요청을 받는다", "GET", "/", "hunsu.home.test", "", fetchMeta{"none", "navigate", "document"}, 200},
		{"다른 사이트의 링크로 연 페이지 이동을 받는다", "GET", "/", "hunsu.home.test", "", link, 200},
		{"다른 사이트가 iframe 으로 넣는 요청은 거부한다", "GET", "/", "hunsu.home.test", "", fetchMeta{"cross-site", "navigate", "iframe"}, 403},
		{"다른 사이트의 폼이 보내는 페이지 이동은 거부한다", "POST", "/", "hunsu.home.test", "", link, 403},
		{"다른 사이트의 링크로는 화면만 열고 API·파일은 열지 않는다", "GET", "/api/index", "hunsu.home.test", "", link, 403},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Host = tt.host
			for key, value := range map[string]string{"Origin": tt.origin, "Sec-Fetch-Site": tt.fetch.site, "Sec-Fetch-Mode": tt.fetch.mode, "Sec-Fetch-Dest": tt.fetch.dest} {
				if value != "" {
					req.Header.Set(key, value)
				}
			}
			rec := httptest.NewRecorder()
			server.HostPolicy([]string{"hunsu.home.test", "127.0.0.1"}).Guard(ok).ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("%s %s Host=%s Origin=%q %+v = %d, want %d", tt.method, tt.path, tt.host, tt.origin, tt.fetch, rec.Code, tt.want)
			}
		})
	}
}
