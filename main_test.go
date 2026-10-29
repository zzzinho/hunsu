package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	defaults := options{dir: ".", open: true}
	tests := []struct {
		name    string
		args    []string
		want    options
		wantErr error
	}{
		{"폴더를 생략하면 현재 디렉터리를 연다", nil, defaults, nil},
		{"폴더를 인자로 받는다", []string{"designs"}, options{dir: "designs", open: true}, nil},
		{"폴더 앞의 옵션을 읽는다", []string{"-port", "8888", "designs"}, options{dir: "designs", port: 8888, open: true}, nil},
		{"폴더 뒤의 옵션도 읽는다", []string{"designs", "-no-open", "-provider", "codex"}, options{dir: "designs", provider: "codex"}, nil},
		{"폴더를 둘 이상 주면 거부한다", []string{"a", "-no-open", "b"}, options{}, errTooManyFolders},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs(tt.args, io.Discard)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("parseArgs(%q) error = %v, want %v", tt.args, err, tt.wantErr)
			}
			if err == nil && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseArgs(%q) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}

func TestOpenURL(t *testing.T) {
	tests := []struct {
		name   string
		script string
		want   string
	}{
		{"브라우저를 열면 아무것도 알리지 않는다", "exit 0", ""},
		{"브라우저를 열지 못하면 이유를 알린다", "exit 1", "hunsu: could not open the browser: exit status 1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "open"), []byte("#!/bin/sh\n"+tt.script+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			var out strings.Builder
			openURL("http://127.0.0.1:7777/", &out)
			if out.String() != tt.want {
				t.Errorf("openURL() 출력 = %q, want %q", out.String(), tt.want)
			}
		})
	}
}

func TestUsage(t *testing.T) {
	t.Run("도움말에 폴더 인자를 보인다", func(t *testing.T) {
		var out strings.Builder
		parseArgs([]string{"-h"}, &out)
		if !strings.Contains(out.String(), "[folder]") {
			t.Errorf("-h output does not mention the folder argument:\n%s", out.String())
		}
	})
}
