package server

import (
	"net"
	"net/http"
	"net/url"
	"slices"
)

// HostGuard 는 hosts 에 있는 호스트 이름으로 온 요청만 받는다. 출처 검사는 Guard 와 같되 https 출처도 받는다.
// 게이트웨이가 TLS 를 끝내고 파드에는 http 로 넘기므로, 화면의 출처(https)와 요청의 scheme(http)이 다르다.
func HostGuard(hosts []string, next http.Handler) http.Handler {
	allowed := func(host string) bool { return slices.Contains(hosts, host) }
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed(hostname(r.Host)) {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		origin, site := r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site")
		if (origin != "" && !allowedOrigin(origin, allowed)) || site == "cross-site" || site == "same-site" {
			http.Error(w, "cross-origin request", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func allowedOrigin(origin string, allowed func(string) bool) bool {
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && allowed(u.Hostname())
}

func hostname(hostport string) string {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return hostport
	}
	return host
}
