package server

import (
	"net"
	"net/http"
)

// Guard 는 로컬 서버를 다른 웹사이트로부터 지킨다. 서버는 127.0.0.1 만 받지만, 사용자가 연 웹사이트는 브라우저를 통해 닿는다.
// 호스트 이름이 다르면 DNS rebinding 이고, 출처가 다르면 CSRF 다. 브라우저는 <link>·<img>·페이지 이동에 Origin 을 붙이지 않아
// Sec-Fetch-Site 로도 거른다. 둘 다 없는 요청은 브라우저가 아닌 로컬 프로그램(MCP 클라이언트, curl)이다.
func Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		origin, site := r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site")
		if (origin != "" && !sameOrigin(r)) || site == "cross-site" || site == "same-site" {
			http.Error(w, "cross-origin request", http.StatusForbidden)
			return
		}
		// 다른 웹사이트가 hunsu 를 투명한 iframe 으로 덮어 클릭을 훔치지 못하게 한다(clickjacking). 렌더 화면은 같은 출처라 괜찮다.
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		next.ServeHTTP(w, r)
	})
}

// sameOrigin 은 요청이 hunsu 화면(자기 출처)에서 왔는지다.
func sameOrigin(r *http.Request) bool { return r.Header.Get("Origin") == "http://"+r.Host }
