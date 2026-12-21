package main

import (
	"errors"
	"flag"
	"reflect"
	"strings"
	"testing"
)

func TestParseServeArgs(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		want       serveOptions
		wantErr    error
		wantOutput string
	}{
		{"폴더만 주면 127.0.0.1:7790 에서 로컬 호스트 이름만 받는다", []string{"koko"}, serveOptions{dir: "koko", addr: "127.0.0.1:7790", hosts: []string{"127.0.0.1", "localhost"}}, nil, ""},
		{"주소를 바꾼다", []string{"-addr", ":7790", "koko"}, serveOptions{dir: "koko", addr: ":7790", hosts: []string{"127.0.0.1", "localhost"}}, nil, ""},
		{"-host 를 여러 번 주면 준 이름만 받는다", []string{"-host", "hunsu.home.test", "-host", "localhost", "koko"}, serveOptions{dir: "koko", addr: "127.0.0.1:7790", hosts: []string{"hunsu.home.test", "localhost"}}, nil, ""},
		{"폴더가 없으면 거부한다", []string{"-addr", ":7790"}, serveOptions{}, errServeFolder, "Usage: hunsu serve"},
		{"폴더를 둘 이상 주면 거부한다", []string{"a", "b"}, serveOptions{}, errServeFolder, "Usage: hunsu serve"},
		{"도움말을 보인다", []string{"-h"}, serveOptions{}, flag.ErrHelp, "Usage: hunsu serve"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			got, err := parseServeArgs(tt.args, &out)
			if !errors.Is(err, tt.wantErr) || !reflect.DeepEqual(got, tt.want) || !strings.Contains(out.String(), tt.wantOutput) {
				t.Errorf("parseServeArgs(%q) = %+v, %v, 출력 %q; want %+v, %v, %q 포함", tt.args, got, err, out.String(), tt.want, tt.wantErr, tt.wantOutput)
			}
		})
	}
}
