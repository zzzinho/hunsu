package claude_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"hunsu/internal/claude"
	"hunsu/internal/llm"
)

func TestCLI_Run(t *testing.T) {
	tests := []struct {
		name   string
		script string
		prompt string
		tools  *llm.MCPServer
		// child 는 스크립트가 띄운 하위 프로세스의 PID 를 적는 파일이다. Run 이 끝난 뒤 그 프로세스가 남아 있으면 안 된다.
		child   string
		want    string
		wantErr string
	}{
		{"claude 출력을 진행 이벤트로 바꿔 전달한다", "edit.sh", "", nil, "", "start write write:a.html reply:고쳤습니다", ""},
		{"프롬프트를 표준 입력으로 넘긴다", "echo.sh", "-로 시작하는 요청", nil, "", "reply:-로 시작하는 요청", ""},
		{"hunsu 도구의 토큰은 환경 변수로 넘긴다", "token.sh", "", hunsuTools, "", "reply:secret-token", ""},
		{"claude 가 실패하면 표준 에러를 담아 알린다", "fail.sh", "", nil, "", "", "boom"},
		{"취소하면 claude 가 띄운 하위 프로세스까지 멈춘다", "hang.sh", "", nil, "child.pid", "", "claude failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := filepath.Abs(filepath.Join("testdata", tt.script))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			dir := t.TempDir()
			var events []string
			err = claude.CLI{Path: path}.Run(ctx, llm.Request{Dir: dir, Prompt: tt.prompt, Tools: tt.tools},
				func(e llm.Event) { events = append(events, e.String()) })
			got := strings.Join(events, " ")
			left := tt.child != "" && running(t, filepath.Join(dir, tt.child))
			if got != tt.want || !errorContains(err, tt.wantErr) || left {
				t.Errorf("Run() = %q, %v, 하위 프로세스 남음 %v; want %q, 에러 %q 포함", got, err, left, tt.want, tt.wantErr)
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
		{"설치하고 로그인했으면 쓸 수 있다", "auth-ok.sh", llm.Status{Ready: true}},
		{"로그인하지 않았으면 로그인 명령을 알린다", "auth-no.sh", llm.Status{Problem: llm.NotLoggedIn, Fix: "claude auth login"}},
		{"설치하지 않았으면 설치 명령을 알린다", "none.sh", llm.Status{Problem: llm.NotInstalled, Fix: "brew install --cask claude-code"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := filepath.Abs(filepath.Join("testdata", tt.script))
			if err != nil {
				t.Fatal(err)
			}
			if got := (claude.CLI{Path: path}).Status(t.Context()); got != tt.want {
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
		{"opus 를 기본(첫 번째)으로 sonnet, haiku 를 고를 수 있다", "opus sonnet haiku"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ids []string
			for _, m := range (claude.CLI{}).Models() {
				ids = append(ids, m.ID)
			}
			if got := strings.Join(ids, " "); got != tt.want {
				t.Errorf("Models() = %q, want %q", got, tt.want)
			}
		})
	}
}

// running 은 pidFile 에 적힌 프로세스가 아직 살아 있는지다. 끝난 프로세스가 거둬질 때까지 잠시 기다려 본다.
// 살아 있으면 테스트가 남기지 않게 끝낸다.
func running(t *testing.T, pidFile string) bool {
	t.Helper()
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if syscall.Kill(pid, 0) != nil {
			return false
		}
	}
	syscall.Kill(pid, syscall.SIGKILL)
	return true
}

func errorContains(err error, want string) bool {
	if want == "" {
		return err == nil
	}
	return err != nil && strings.Contains(err.Error(), want)
}
