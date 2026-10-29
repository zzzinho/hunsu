package mcp_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"hunsu/internal/mcp"
)

type tokenResult struct {
	saved  string
	served int
	perm   fs.FileMode
	err    error
}

func TestLoadToken(t *testing.T) {
	const fresh = "<새 토큰>"
	tests := []struct {
		name     string
		existing string
		callers  int
		want     tokenResult
	}{
		{"토큰 파일이 없으면 새로 만들어 본인만 읽을 수 있게 저장한다", "", 1, tokenResult{fresh, 1, 0o600, nil}},
		{"토큰 파일이 있으면 그 토큰을 그대로 쓴다", "saved-token", 1, tokenResult{"saved-token", 1, 0o600, nil}},
		{"토큰 파일이 비어 있으면 새로 만든다", "\n", 1, tokenResult{fresh, 1, 0o600, nil}},
		{"여럿이 동시에 처음 실행해도 모두 저장된 같은 토큰을 쓴다", "", 20, tokenResult{fresh, 20, 0o600, nil}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "hunsu", "mcp-token")
			if tt.existing != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tt.existing), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			tokens, errs := make([]string, tt.callers), make([]error, tt.callers)
			var wg sync.WaitGroup
			for i := range tt.callers {
				wg.Go(func() { tokens[i], errs[i] = mcp.LoadToken(path) })
			}
			wg.Wait()
			saved, _ := os.ReadFile(path)
			info, statErr := os.Stat(path)
			got := tokenResult{saved: string(saved), err: errors.Join(append(errs, statErr)...)}
			if statErr == nil {
				got.perm = info.Mode().Perm()
			}
			for _, token := range tokens {
				if token == got.saved {
					got.served++
				}
			}
			if len(got.saved) == 64 {
				got.saved = fresh
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("LoadToken() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
