package mcp

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MCP 클라이언트에 한 번 등록한 주소와 헤더가 계속 쓰이도록 토큰을 파일에 남겨 재사용한다.
// 파일이 비어 있으면(쓰다가 멈춘 경우) 새로 만든다. 빈 토큰은 어떤 요청과도 맞지 않는다.
func LoadToken(path string) (string, error) {
	if token, err := readToken(path); err != nil || token != "" {
		return token, err
	}
	secret := make([]byte, 32)
	rand.Read(secret)
	token := hex.EncodeToString(secret)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(token)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return "", err
	}
	// 여럿이 동시에 처음 실행하면 링크를 먼저 건 쪽의 토큰만 남는다. 나머지는 그 토큰을 쓴다.
	err = os.Link(tmp.Name(), path)
	if errors.Is(err, fs.ErrExist) {
		if saved, err := readToken(path); err != nil || saved != "" {
			return saved, err
		}
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return "", err
	}
	return token, nil
}

func readToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(data)), err
}
