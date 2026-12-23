package studio

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"

	"hunsu/internal/changes"
	"hunsu/internal/screen"
)

const (
	// 화면이 보내는 본문 하나의 크기다. 큰 프로젝트의 첫 렌더 보고가 가장 크다.
	maxBody = 8 << 20
	// 화면에 보이는 바뀐 기록의 수다.
	recentChanges = 30
)

type undoRequest struct {
	Seq int `json:"seq"`
}

// selectRequest 의 Was 가 있으면 지금 선택이 그것일 때만 바꾼다.
type selectRequest struct {
	Address string  `json:"address"`
	Was     *string `json:"was"`
}

// write 는 이 서버의 화면이 보낸 JSON 만 읽어 do 에 넘긴다.
func write[T any](do func(http.ResponseWriter, T)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !fromScreen(r) {
			http.Error(w, "only the hunsu screen can write", http.StatusForbidden)
			return
		}
		if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			http.Error(w, "send application/json", http.StatusUnsupportedMediaType)
			return
		}
		var in T
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "the body is too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "the body is not valid JSON", http.StatusBadRequest)
			return
		}
		do(w, in)
	})
}

// fromScreen 은 server.Policy 가 넘긴 요청 가운데 이 화면이 보낸 것을 고른다. 정책은 출처가 없는 프로그램의 요청도,
// 이름이 같고 포트가 다른 출처도 넘긴다. 게이트웨이가 TLS 를 끝내므로 http 와 https 는 가르지 않는다.
func fromScreen(r *http.Request) bool {
	_, host, ok := strings.Cut(r.Header.Get("Origin"), "://")
	return ok && host == r.Host
}

func recent(log *changes.Log, w http.ResponseWriter) {
	list, undoable := log.Recent(recentChanges)
	writeJSON(w, struct {
		Changes  []changes.Change `json:"changes"`
		Undoable int              `json:"undoable"`
	}{list, undoable})
}

func undo(log *changes.Log, w http.ResponseWriter, in undoRequest) {
	change, err := log.Undo(changes.User, in.Seq)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]int{"seq": change.Seq})
}

func selection(s *screen.Screen, w http.ResponseWriter, in selectRequest) {
	var to *screen.Address
	if in.Address != "" {
		address, err := screen.ParseAddress(in.Address)
		if err != nil {
			fail(w, err)
			return
		}
		to = &address
	}
	if in.Was != nil {
		s.SelectFrom(*in.Was, to)
	} else {
		s.Select(to)
	}
	w.WriteHeader(http.StatusNoContent)
}

func rendered(o Options, w http.ResponseWriter, in screen.Report) {
	files, err := o.Workspace.Index()
	if err != nil {
		fail(w, err)
		return
	}
	if err := o.Screen.Report(in, files.Frames); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
