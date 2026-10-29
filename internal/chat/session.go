package chat

import (
	"errors"
	"io/fs"
	"os"
)

// 대화 ID 는 provider 마다 형식이 달라 provider 별 파일에 둔다.
type session struct {
	state *os.Root
	file  string
}

func newSession(state *os.Root, provider string) session {
	return session{state: state, file: "session-" + provider}
}

// load 는 저장한 대화 ID 다. 없으면 빈 문자열이다.
func (s session) load() (string, error) {
	data, err := s.state.ReadFile(s.file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}

func (s session) save(id string) error {
	return s.state.WriteFile(s.file, []byte(id), 0o644)
}

func (s session) reset() error {
	if err := s.state.Remove(s.file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
