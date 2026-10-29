package codex_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hunsu/internal/codex"
	"hunsu/internal/llm"
)

func TestCLI_Run(t *testing.T) {
	tests := []struct {
		name    string
		script  string
		prompt  string
		tools   *llm.MCPServer
		want    string
		wantErr string
	}{
		{"codex 출력을 진행 이벤트로 바꿔 전달한다", "edit.sh", "", nil, "start write:a.html answer reply:고쳤습니다", ""},
		{"프롬프트를 표준 입력으로 넘긴다", "echo.sh", "-로 시작하는 요청", nil, "answer reply:-로 시작하는 요청", ""},
		{"종료 코드가 0 이어도 턴이 실패했으면 실패를 알린다", "turn-failed.sh", "", nil, "fail:모델을 쓸 수 없다", "모델을 쓸 수 없다"},
		{"hunsu 도구의 토큰은 환경 변수로 넘긴다", "token.sh", "", hunsuTools, "answer reply:secret-token", ""},
		{"codex 가 실패하면 표준 에러를 담아 알린다", "fail.sh", "", nil, "", "boom"},
		{"취소하면 곧바로 멈춘다", "hang.sh", "", nil, "", "codex failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := filepath.Abs(filepath.Join("testdata", tt.script))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			var events []string
			start := time.Now()
			err = codex.CLI{Path: path}.Run(ctx, llm.Request{Dir: t.TempDir(), Prompt: tt.prompt, Tools: tt.tools},
				func(e llm.Event) { events = append(events, e.String()) })
			got := strings.Join(events, " ")
			if got != tt.want || !errorContains(err, tt.wantErr) || time.Since(start) > 3*time.Second {
				t.Errorf("Run() = %q, %v (%s 걸림); want %q, 에러 %q 포함", got, err, time.Since(start), tt.want, tt.wantErr)
			}
		})
	}
}

func TestCLI_Status(t *testing.T) {
	tests := []struct {
		name   string
		script string
		want   llm.Status
	}{
		{"설치하고 로그인했으면 쓸 수 있다", "login-ok.sh", llm.Status{Ready: true}},
		{"로그인하지 않았으면 로그인 명령을 알린다", "login-no.sh", llm.Status{Problem: llm.NotLoggedIn, Fix: "codex login"}},
		{"설치하지 않았으면 설치 명령을 알린다", "none.sh", llm.Status{Problem: llm.NotInstalled, Fix: "brew install --cask codex"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := filepath.Abs(filepath.Join("testdata", tt.script))
			if err != nil {
				t.Fatal(err)
			}
			if got := (codex.CLI{Path: path}).Status(t.Context()); got != tt.want {
				t.Errorf("Status() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCLI_Models(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"gpt-5.6-sol 을 기본(첫 번째)으로 terra, luna 를 고를 수 있다", "gpt-5.6-sol gpt-5.6-terra gpt-5.6-luna"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ids []string
			for _, m := range (codex.CLI{}).Models() {
				ids = append(ids, m.ID)
			}
			if got := strings.Join(ids, " "); got != tt.want {
				t.Errorf("Models() = %q, want %q", got, tt.want)
			}
		})
	}
}

func errorContains(err error, want string) bool {
	if want == "" {
		return err == nil
	}
	return err != nil && strings.Contains(err.Error(), want)
}
