package mcptools_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"hunsu/internal/chat"
	"hunsu/internal/llm"
	"hunsu/internal/mcp"
	"hunsu/internal/mcptools"
	"hunsu/internal/project"
	"hunsu/internal/project/projecttest"
	"hunsu/internal/ui"
)

type idleProvider struct{}

func (idleProvider) Status(context.Context) llm.Status { return llm.Status{Ready: true} }

func (idleProvider) Name() string { return "idle" }

func (idleProvider) Models() []llm.Model { return nil }

func (idleProvider) Run(context.Context, llm.Request, func(llm.Event)) error { return nil }

type fakeRenderer struct{}

func (fakeRenderer) Screenshot(_ context.Context, page string, width, _ int) ([]byte, error) {
	return fmt.Appendf(nil, "%s@%d", page, width), nil
}

type fixture struct {
	dir     string
	project *project.Project
	chat    *chat.Service
	hub     *ui.Hub
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	p, dir := projecttest.New(t, map[string]string{"a.html": "a", "design.css": ":root{}", "assets/logo.png": "png"})
	svc, err := chat.New(p, idleProvider{}, chat.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{dir: dir, project: p, chat: svc, hub: ui.NewHub()}
}

// call 은 Chrome 이 있을 때의 도구를 불러 결과를 글로 돌려준다. 실패는 "error: ", 이미지는 "image:" 로 시작한다.
func (f *fixture) call(t *testing.T, name, args string) string {
	t.Helper()
	for _, tool := range mcptools.New(f.project, f.chat, f.hub, fakeRenderer{}) {
		if tool.Name != name {
			continue
		}
		out, err := tool.Call(context.Background(), json.RawMessage(args))
		if err != nil {
			return "error: " + err.Error()
		}
		if out.Image != nil {
			return "image:" + string(out.Image) + " / " + out.Text
		}
		return out.Text
	}
	t.Fatalf("%s 도구가 없다", name)
	return ""
}

func names(tools []mcp.Tool) []string {
	var out []string
	for _, tool := range tools {
		out = append(out, tool.Name)
	}
	return out
}

func TestNew(t *testing.T) {
	tests := []struct {
		name     string
		renderer mcptools.Renderer
		want     []string
	}{
		{"Chrome 이 있으면 화면 확인 도구까지 내놓는다", fakeRenderer{}, []string{"get_context", "checkpoint", "undo", "open_page", "screenshot"}},
		{"Chrome 이 없으면 screenshot 도구를 내놓지 않는다", nil, []string{"get_context", "checkpoint", "undo", "open_page"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if got := names(mcptools.New(f.project, f.chat, f.hub, tt.renderer)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("New() 도구 = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRender(t *testing.T) {
	tests := []struct {
		name     string
		renderer mcptools.Renderer
		want     []string
	}{
		{"브라우저 채팅의 provider 에는 화면 확인 도구만 준다", fakeRenderer{}, []string{"screenshot"}},
		{"Chrome 이 없으면 아무 도구도 주지 않는다", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if got := names(mcptools.Render(f.project, tt.renderer)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Render() 도구 = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetContext(t *testing.T) {
	tests := []struct {
		name  string
		state ui.State
		want  string
	}{
		{"디자인 폴더, 페이지, 에셋, 디자인 시스템, 보고 있는 페이지, 선택한 요소를 알려준다",
			ui.State{Page: "a.html", Selection: &ui.Selection{Selector: "h1", HTML: "<h1>안녕</h1>"}},
			`{"folder":"<dir>","pages":["a.html"],"assets":["assets/logo.png"],"designSystem":{"design.css":":root{}"},"currentPage":"a.html","selection":{"selector":"h1","html":"<h1>안녕</h1>"}}`},
		{"아무것도 선택하지 않았으면 selection 은 null 이다",
			ui.State{Page: "a.html"},
			`{"folder":"<dir>","pages":["a.html"],"assets":["assets/logo.png"],"designSystem":{"design.css":":root{}"},"currentPage":"a.html","selection":null}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.hub.Update(tt.state)
			if got := strings.ReplaceAll(f.call(t, "get_context", `{}`), f.dir, "<dir>"); got != tt.want {
				t.Errorf("get_context = %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestUndo(t *testing.T) {
	tests := []struct {
		name       string
		checkpoint bool
		want       [2]string
	}{
		{"checkpoint 뒤에 undo 하면 그 시점으로 돌아간다", true, [2]string{"restored the last checkpoint", "a"}},
		{"되돌릴 시점이 없으면 실패를 알리고 그대로 둔다", false, [2]string{"error: nothing to undo", "에이전트가 고침"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if tt.checkpoint {
				f.call(t, "checkpoint", `{}`)
			}
			if err := f.project.Write("a.html", []byte("에이전트가 고침")); err != nil {
				t.Fatal(err)
			}
			out := f.call(t, "undo", `{}`)
			data, _ := f.project.Read("a.html")
			if got := [2]string{out, string(data)}; got != tt.want {
				t.Errorf("undo 결과, a.html = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOpenPage(t *testing.T) {
	tests := []struct {
		name     string
		args     string
		browsers int
		want     string
		wantSent []ui.Command
	}{
		{"연결된 브라우저에 페이지를 열라고 보낸다", `{"page":"a.html"}`, 1, "opened a.html in 1 browser(s)", []ui.Command{{Kind: ui.Open, Page: "a.html"}}},
		{"브라우저가 연결되어 있지 않으면 실패를 알린다", `{"page":"a.html"}`, 0, "error: no browser is connected. Ask the user to open hunsu in a browser", nil},
		{"없는 페이지는 열지 않는다", `{"page":"none.html"}`, 1, "error: none.html is not a page", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			var inboxes []<-chan ui.Command
			for range tt.browsers {
				inbox, cancel := f.hub.Subscribe()
				t.Cleanup(cancel)
				inboxes = append(inboxes, inbox)
			}
			out := f.call(t, "open_page", tt.args)
			var sent []ui.Command
			for _, inbox := range inboxes {
				select {
				case command := <-inbox:
					sent = append(sent, command)
				default:
				}
			}
			if out != tt.want || !reflect.DeepEqual(sent, tt.wantSent) {
				t.Errorf("open_page = %q, 보낸 명령 %v; want %q, %v", out, sent, tt.want, tt.wantSent)
			}
		})
	}
}

func TestScreenshot(t *testing.T) {
	tests := []struct {
		name string
		args string
		want string
	}{
		{"페이지를 요청한 너비로 렌더한 이미지와 그 너비를 돌려준다", `{"page":"a.html","width":390}`, "image:a.html@390 / a.html, 390px wide"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := newFixture(t).call(t, "screenshot", tt.args); got != tt.want {
				t.Errorf("screenshot = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSpecs(t *testing.T) {
	tests := []struct {
		name     string
		renderer mcptools.Renderer
	}{
		{"Chrome 이 있으면 screenshot 까지 hunsu 의 도구와 같은 이름·설명·인자를 알린다", fakeRenderer{}},
		{"Chrome 이 없으면 screenshot 을 빼고 hunsu 의 도구와 같은 이름·설명·인자를 알린다", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			want := withoutCalls(mcptools.New(f.project, f.chat, f.hub, tt.renderer))
			if got := withoutCalls(mcptools.Specs(tt.renderer != nil)); !reflect.DeepEqual(got, want) {
				t.Errorf("Specs() = %v, want %v", got, want)
			}
		})
	}
}

func withoutCalls(tools []mcp.Tool) []mcp.Tool {
	out := make([]mcp.Tool, len(tools))
	for i, tool := range tools {
		tool.Call = nil
		out[i] = tool
	}
	return out
}
