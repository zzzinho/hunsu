package watch_test

import (
	"os"
	"path/filepath"
	"testing"

	"hunsu/internal/project/projecttest"
	"hunsu/internal/watch"
)

func TestList_Changed(t *testing.T) {
	tests := []struct {
		name  string
		write string
		polls int
		want  bool
	}{
		{"페이지가 생기면 목록이 바뀌었다고 알린다", "b.html", 1, true},
		{"있던 파일의 내용만 바뀌면 알리지 않는다", "a.html", 1, false},
		{"한 번 알린 변경은 다시 알리지 않는다", "b.html", 2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, dir := projecttest.New(t, map[string]string{"a.html": "a"})
			list := watch.NewList(p)
			if err := os.WriteFile(filepath.Join(dir, tt.write), []byte("changed"), 0o644); err != nil {
				t.Fatal(err)
			}
			var got bool
			for range tt.polls {
				got = list.Changed()
			}
			if got != tt.want {
				t.Errorf("%d 번째 Changed() = %v, want %v", tt.polls, got, tt.want)
			}
		})
	}
}
