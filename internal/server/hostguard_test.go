package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hunsu/internal/server"
)

func TestHostGuard(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	hosts := []string{"hunsu.home.test", "127.0.0.1"}
	tests := []struct {
		name   string
		host   string
		origin string
		site   string
		want   int
	}{
		{"허용한 호스트 이름으로 온 요청을 받는다", "hunsu.home.test", "", "", 200},
		{"허용한 호스트 이름은 포트가 붙어도 받는다", "127.0.0.1:7790", "", "", 200},
		{"허용하지 않은 호스트 이름은 거부한다 (DNS rebinding)", "evil.test", "", "", 403},
		{"파드 IP 처럼 목록에 없는 주소도 거부한다", "10.0.0.7:7790", "", "", 403},
		{"게이트웨이가 TLS 를 끝낸 https 화면의 요청을 받는다", "hunsu.home.test", "https://hunsu.home.test", "same-origin", 200},
		{"http 화면의 요청을 받는다", "127.0.0.1:7790", "http://127.0.0.1:7790", "same-origin", 200},
		{"다른 웹사이트에서 보낸 요청은 거부한다 (CSRF)", "hunsu.home.test", "https://evil.test", "", 403},
		{"출처를 감춘 요청(null)은 거부한다", "hunsu.home.test", "null", "", 403},
		{"http·https 가 아닌 출처는 거부한다", "hunsu.home.test", "ftp://hunsu.home.test", "", 403},
		{"다른 웹사이트가 출처 없이 불러 가는 요청은 거부한다 (<link>·<img>)", "hunsu.home.test", "", "cross-site", 403},
		{"같은 사이트의 다른 페이지가 불러 가는 요청도 거부한다", "hunsu.home.test", "", "same-site", 403},
		{"주소창에 직접 연 요청을 받는다", "hunsu.home.test", "", "none", 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			req.Host = tt.host
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.site != "" {
				req.Header.Set("Sec-Fetch-Site", tt.site)
			}
			rec := httptest.NewRecorder()
			server.HostGuard(hosts, ok).ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("Host=%s Origin=%q Sec-Fetch-Site=%q = %d, want %d", tt.host, tt.origin, tt.site, rec.Code, tt.want)
			}
		})
	}
}
