package studio

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"hunsu/internal/screen"
)

// 바뀌지 않는 동안 중간의 게이트웨이가 연결을 끊지 않게 하는 간격이다.
const keepAlive = 25 * time.Second

// events 는 지금 seq 와 선택, 그 뒤에 바뀐 것을 SSE 로 알린다. 연결이 살아 있는 동안 화면이 열린 것으로 센다.
func events(s *screen.Screen, w http.ResponseWriter, r *http.Request) {
	connection := s.Connect()
	defer connection.Close()
	noStore(w)
	w.Header().Set("Content-Type", "text/event-stream")
	stream := http.NewResponseController(w)
	idle := time.NewTicker(keepAlive)
	defer idle.Stop()
	for {
		var message string
		select {
		case <-r.Context().Done():
			return
		case state := <-connection.Changes():
			data, err := json.Marshal(state)
			if err != nil {
				return
			}
			message = fmt.Sprintf("event: change\ndata: %s\n\n", data)
		case <-idle.C:
			message = ": keep\n\n"
		}
		if _, err := w.Write([]byte(message)); err != nil {
			return
		}
		if err := stream.Flush(); err != nil {
			return
		}
	}
}
