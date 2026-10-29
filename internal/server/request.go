package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

var (
	errBadID   = errors.New("the id must be a number")
	errBadJSON = errors.New("the request body is not valid JSON")
)

// queryID 는 요청 주소의 id 다. 숫자가 아니면 errBadID 다.
func queryID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil {
		return 0, errBadID
	}
	return id, nil
}

// readJSON 은 요청 본문을 v 로 읽는다. 읽을 수 없으면 errBadJSON 이다.
func readJSON(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return fmt.Errorf("%w: %v", errBadJSON, err)
	}
	return nil
}
