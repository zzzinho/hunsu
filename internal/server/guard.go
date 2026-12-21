package server

import (
	"net"
	"net/http"
	"net/url"
	"slices"
)

// Policy 는 가드가 받을 요청이다. 검사는 Guard 한 곳에 있고, v2 와 v3 는 정책만 다르다.
type Policy struct {
	Hosts []string
	// Origin 은 요청의 Origin 헤더가 이 서버의 화면인지다. Origin 이 있을 때만 부른다.
	Origin func(r *http.Request) bool
	// LinkEntry 는 다른 사이트의 링크로 열 수 있는 최상위 페이지의 경로다. 비면 다른 사이트에서 온 요청은 모두 거부한다.
	LinkEntry string
}

// Guard 는 서버를 다른 웹사이트로부터 지킨다. 사용자가 연 웹사이트는 브라우저를 통해 서버에 닿는다.
// 호스트 이름이 다르면 DNS rebinding 이고, 출처가 다르면 CSRF 다. 브라우저는 <link>·<img>·페이지 이동에 Origin 을 붙이지 않아
// Sec-Fetch-Site 로도 거른다. 둘 다 없는 요청은 브라우저가 아닌 프로그램(MCP 클라이언트, curl)이다.
func (p Policy) Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(p.Hosts, hostname(r.Host)) {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		if (r.Header.Get("Origin") != "" && !p.Origin(r)) || (crossSite(r) && !p.linkNavigation(r)) {
			http.Error(w, "cross-origin request", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func crossSite(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	return site == "cross-site" || site == "same-site"
}

// 폼 전송도 navigate 라서 읽기 메서드만 받는다.
func (p Policy) linkNavigation(r *http.Request) bool {
	return p.LinkEntry != "" && r.URL.Path == p.LinkEntry && (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		r.Header.Get("Sec-Fetch-Mode") == "navigate" && r.Header.Get("Sec-Fetch-Dest") == "document"
}

func hostname(hostport string) string {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return hostport
	}
	return host
}

// Guard 는 127.0.0.1 에서 도는 v2 서버의 가드다.
func Guard(next http.Handler) http.Handler {
	return Policy{Hosts: []string{"127.0.0.1", "localhost"}, Origin: sameOrigin}.Guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 다른 웹사이트가 hunsu 를 투명한 iframe 으로 덮어 클릭을 훔치지 못하게 한다(clickjacking). 렌더 화면은 같은 출처라 괜찮다.
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		next.ServeHTTP(w, r)
	}))
}

// sameOrigin 은 요청이 hunsu 화면(자기 출처)에서 왔는지다.
func sameOrigin(r *http.Request) bool { return r.Header.Get("Origin") == "http://"+r.Host }

// HostPolicy 는 게이트웨이 뒤에서 도는 v3 서버의 정책이다. hosts 의 이름으로 온 요청만 받는다.
// 게이트웨이가 TLS 를 끝내고 파드에는 http 로 넘기므로 화면의 출처는 http 와 https 를 모두 받는다.
func HostPolicy(hosts []string) Policy {
	return Policy{
		Hosts: hosts,
		Origin: func(r *http.Request) bool {
			u, err := url.Parse(r.Header.Get("Origin"))
			return err == nil && (u.Scheme == "http" || u.Scheme == "https") && slices.Contains(hosts, u.Hostname())
		},
		LinkEntry: "/",
	}
}
