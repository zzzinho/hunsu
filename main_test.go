package main

import (
	"context"
	"errors"
	"flag"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseArgs(t *testing.T) {
	defaults := options{dir: "design", create: true, open: true}
	tests := []struct {
		name       string
		args       []string
		want       options
		wantErr    error
		wantOutput string
	}{
		{"폴더를 생략하면 ./design 을 열고, 없으면 만든다", nil, defaults, nil, ""},
		{"옵션만 주고 폴더를 생략해도 ./design 을 연다", []string{"-no-open"}, options{dir: "design", create: true}, nil, ""},
		{"폴더를 인자로 받고, 없어도 만들지 않는다", []string{"designs"}, options{dir: "designs", open: true}, nil, ""},
		{"현재 디렉터리는 . 으로 연다", []string{"."}, options{dir: ".", open: true}, nil, ""},
		{"폴더 앞의 옵션을 읽는다", []string{"-port", "8888", "designs"}, options{dir: "designs", port: 8888, open: true}, nil, ""},
		{"폴더 뒤의 옵션도 읽는다", []string{"designs", "-no-open", "-provider", "codex"}, options{dir: "designs", provider: "codex"}, nil, ""},
		{"폴더를 둘 이상 주면 거부한다", []string{"a", "-no-open", "b"}, options{}, errTooManyFolders, ""},
		{"도움말에 폴더 인자를 보인다", []string{"-h"}, options{}, flag.ErrHelp, "[folder]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			got, err := parseArgs(tt.args, &out)
			if !errors.Is(err, tt.wantErr) || !reflect.DeepEqual(got, tt.want) || !strings.Contains(out.String(), tt.wantOutput) {
				t.Errorf("parseArgs(%q) = %+v, %v, 출력 %q; want %+v, %v, %q 포함", tt.args, got, err, out.String(), tt.want, tt.wantErr, tt.wantOutput)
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

func TestServe(t *testing.T) {
	tests := []struct {
		name string
		want []string
	}{
		{"끝내라는 신호를 받으면 처리 중인 요청을 취소하고, 요청이 끝난 뒤에 돌아온다", []string{"요청 취소됨", "요청 끝남", "serve 끝남"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			var got []string
			record := func(s string) {
				mu.Lock()
				defer mu.Unlock()
				got = append(got, s)
			}
			started := make(chan struct{})
			// 요청이 취소된 뒤 provider 를 끝내고 정리하는 데 걸리는 시간을 흉내 낸다.
			h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				<-r.Context().Done()
				record("요청 취소됨")
				time.Sleep(100 * time.Millisecond)
				record("요청 끝남")
			})
			ctx, signal := context.WithCancel(context.Background())
			defer signal()
			done := make(chan error, 1)
			go func() { done <- serve(ctx, ln, h) }()
			go http.Get("http://" + ln.Addr().String() + "/")
			<-started
			signal()
			select {
			case err = <-done:
				record("serve 끝남")
			case <-time.After(5 * time.Second):
				t.Fatal("serve 가 돌아오지 않았다")
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("serve() = %v, 순서 %q; want nil, %q", err, got, tt.want)
			}
		})
	}
}
