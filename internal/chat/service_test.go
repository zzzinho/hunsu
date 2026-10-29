package chat_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"hunsu/internal/chat"
	"hunsu/internal/history"
	"hunsu/internal/llm"
	"hunsu/internal/project"
	"hunsu/internal/project/projecttest"
	"hunsu/internal/ui"
)

type files map[string]string

// does 는 provider 대역이 한 번 실행할 때 하는 일이다. writes·reply 의 {dir} 은 실행한 폴더 이름(비교안 번호)으로 바뀐다.
type does struct {
	writes files
	reply  string
	err    error
	// noStart 면 시작 이벤트 없이 err 로 끝난다.
	noStart bool
	// failIn 폴더(비교안 번호)에서 실행하면 실패한다.
	failIn string
}

// gate 가 있으면 provider 대역이 시작한 뒤 started 를 닫고 release 가 닫힐 때까지 기다린다.
type gate struct {
	started, release chan struct{}
	once             sync.Once
}

type fakeProvider struct {
	mu       sync.Mutex
	name     string
	does     does
	gate     *gate
	requests []llm.Request
}

// 제한 시간 없이 상태를 물으면 쓸 수 없다고 답한다. 상태 확인 CLI 가 멈춰도 hunsu 가 기다리지 않게 하는지 본다.
func (f *fakeProvider) Status(ctx context.Context) llm.Status {
	if _, ok := ctx.Deadline(); !ok {
		return llm.Status{Problem: "no deadline"}
	}
	return llm.Status{Ready: true}
}

func (f *fakeProvider) Name() string { return cmp.Or(f.name, "fake") }

func (f *fakeProvider) Models() []llm.Model {
	return []llm.Model{{ID: "fast", Label: "빠름"}, {ID: "slow", Label: "느림"}}
}

func (f *fakeProvider) set(d does) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.does = d
}

func (f *fakeProvider) Run(ctx context.Context, req llm.Request, emit func(llm.Event)) error {
	f.mu.Lock()
	f.requests = append(f.requests, req)
	d, g := f.does, f.gate
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.noStart {
		return d.err
	}
	emit(llm.Event{Kind: llm.Started, SessionID: "s1"})
	if g != nil {
		g.once.Do(func() { close(g.started) })
		<-g.release
	}
	dir := filepath.Base(req.Dir)
	if dir == d.failIn {
		return errors.New("안 " + dir + " 실패")
	}
	for name, body := range d.writes {
		if err := os.WriteFile(filepath.Join(req.Dir, name), []byte(strings.ReplaceAll(body, "{dir}", dir)), 0o644); err != nil {
			return err
		}
	}
	if d.reply != "" {
		emit(llm.Event{Kind: llm.Replied, Text: strings.ReplaceAll(d.reply, "{dir}", dir)})
	}
	return d.err
}

type fixture struct {
	t       *testing.T
	svc     *chat.Service
	runner  *fakeProvider
	project *project.Project
	// mark 는 대상 기능을 부르기 전까지 provider 가 받은 요청 수다.
	mark    int
	emitted []chat.Event
}

var hunsuTools = &llm.MCPServer{Name: "hunsu", URL: "http://127.0.0.1:7777/mcp/render", Token: "t"}

const designBlock = "[Design system]\n<design.css>\n:root { --color-primary: red; }\n</design.css>\n"

var errBoom = errors.New("boom")

func newFixture(t *testing.T) *fixture {
	t.Helper()
	p, _ := projecttest.New(t, map[string]string{"a.html": "a", "design.css": ":root { --color-primary: red; }"})
	f := &fixture{t: t, runner: &fakeProvider{}, project: p}
	f.restart()
	return f
}

func (f *fixture) restart() {
	svc, err := chat.New(f.project, f.runner, chat.Options{Tools: hunsuTools})
	f.must(err)
	f.svc = svc
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) record(e chat.Event) { f.emitted = append(f.emitted, e) }

func discard(chat.Event) {}

// call 은 before 를 차례로 일으킨 뒤 provider 대역이 d 를 하게 두고 target 을 부른다.
// during 이 있으면 during 이 provider 를 실행하는 동안 부른다.
func (f *fixture) call(before []step, during step, d does, target func()) {
	f.t.Helper()
	for _, s := range before {
		s(f)
	}
	f.mark = len(f.runner.requests)
	f.runner.set(d)
	if during == nil {
		target()
		return
	}
	g := &gate{started: make(chan struct{}), release: make(chan struct{})}
	f.runner.gate = g
	done := make(chan struct{})
	go func() {
		defer close(done)
		during(f)
	}()
	<-g.started
	target()
	close(g.release)
	<-done
	f.runner.gate = nil
}

// step 은 대상 기능을 부르기 전에 일어난 일이다.
type step func(f *fixture)

func requested(d does, turn chat.Turn) step {
	return func(f *fixture) {
		f.runner.set(d)
		f.svc.Send(context.Background(), turn, discard)
	}
}

// sent 는 파일을 고치지 않고 끝난 요청이다.
func sent(prompt string) step { return requested(does{}, chat.Turn{Prompt: prompt}) }

// wrote 는 a.html 을 보며 보낸 요청 "고쳐" 에 LLM 이 name 을 body 로 고친 것이다.
func wrote(name, body string) step {
	return requested(does{writes: files{name: body}}, chat.Turn{Page: "a.html", Prompt: "고쳐"})
}

// notStarted 는 provider 가 대화를 시작하지 못한 요청이다. 로그인하지 않았거나, 이어갈 대화를 찾지 못했다.
var notStarted = requested(does{noStart: true, err: errors.New("no conversation found")}, chat.Turn{Prompt: "이어서"})

// cancelled 는 provider 가 시작하기 전에 사용자가 취소한 요청이다.
func cancelled(f *fixture) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.svc.Send(ctx, chat.Turn{Prompt: "취소"}, discard)
}

// lockedSession 은 저장한 대화 ID 를 읽을 수 없게 한다.
func lockedSession(f *fixture) { f.must(os.Chmod(f.project.StatePath("session-"+f.runner.Name()), 0)) }

func edited(name, body string) step {
	return func(f *fixture) { f.must(f.project.Write(name, []byte(body))) }
}

func removed(name string) step { return func(f *fixture) { f.must(f.project.Remove(name)) } }

func uploaded(name string) step {
	return func(f *fixture) { f.must(f.project.AddAsset(name, strings.NewReader("png"))) }
}

func restarted(f *fixture) { f.restart() }

func switchedTo(provider string) step {
	return func(f *fixture) {
		f.runner.name = provider
		f.restart()
	}
}

func restored(id int) step { return func(f *fixture) { f.svc.Restore(id, "a.html") } }

// takes 는 비교안마다 a.html 을 "안 <번호>" 로 고친다.
var takes = does{writes: files{"a.html": "안 {dir}"}}

// madeVariants 는 a.html 을 보며 "둥글게" 를 비교안 2개로 만든 것이다.
func madeVariants(d does) step {
	return func(f *fixture) {
		f.runner.set(d)
		f.svc.SendVariants(context.Background(), chat.Turn{Page: "a.html", Prompt: "둥글게"}, 2, discard)
	}
}

func chose(id int) step { return func(f *fixture) { f.svc.ChooseVariant(id, "a.html") } }

// brokeTake 는 비교안 id 의 design.css 를 읽을 수 없게 한다. fixedTake 는 되돌린다.
func brokeTake(id int) step {
	return func(f *fixture) { f.must(os.Chmod(f.project.StatePath("variants", fmt.Sprint(id), "design.css"), 0)) }
}

func fixedTake(id int) step {
	return func(f *fixture) {
		f.must(os.Chmod(f.project.StatePath("variants", fmt.Sprint(id), "design.css"), 0o644))
	}
}

// 아래는 대상 기능을 부른 뒤에 보는 것이다.

func (f *fixture) events() string {
	var out []string
	for _, e := range f.emitted {
		out = append(out, e.String())
	}
	return strings.Join(out, " ")
}

// variantEvents 는 "안 번호/이벤트" 다. 비교안은 동시에 실행되어 순서가 정해지지 않으므로 정렬한다.
func (f *fixture) variantEvents() string {
	var out []string
	for _, e := range f.emitted {
		out = append(out, fmt.Sprintf("%d/%s", e.Variant, e))
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func (f *fixture) lastRequest() llm.Request { return f.runner.requests[len(f.runner.requests)-1] }

func (f *fixture) prompt() string { return f.lastRequest().Prompt }

func (f *fixture) session() string { return f.lastRequest().SessionID }

func (f *fixture) model() string { return f.lastRequest().Model }

func (f *fixture) tools() string {
	if tools := f.lastRequest().Tools; tools != nil {
		return tools.URL
	}
	return "없음"
}

// systemPrompts 는 provider 가 받은 system prompt 가 몇 가지였는지다.
func (f *fixture) systemPrompts() string {
	seen := map[string]bool{}
	for _, r := range f.runner.requests {
		seen[r.SystemPrompt] = true
	}
	return fmt.Sprint(len(seen))
}

func (f *fixture) nextPrompt() string {
	sent("고쳐")(f)
	return f.prompt()
}

func (f *fixture) nextSession() string {
	sent("고쳐")(f)
	return f.session()
}

// variantRequests 는 대상 기능이 provider 에게 보낸 요청을 실행한 폴더 이름순으로 돌려준다.
func (f *fixture) variantRequests() []llm.Request {
	requests := slices.Clone(f.runner.requests[f.mark:])
	slices.SortFunc(requests, func(a, b llm.Request) int { return strings.Compare(a.Dir, b.Dir) })
	return requests
}

func (f *fixture) eachVariant(show func(r llm.Request) string) string {
	var out []string
	for _, r := range f.variantRequests() {
		out = append(out, show(r))
	}
	return strings.Join(out, "\n")
}

func (f *fixture) variantDirs() string {
	return f.eachVariant(func(r llm.Request) string {
		rel, err := filepath.Rel(f.project.StatePath(), r.Dir)
		f.must(err)
		return rel
	})
}

func (f *fixture) variantTools() string {
	return f.eachVariant(func(r llm.Request) string { return fmt.Sprint(r.Tools) })
}

func (f *fixture) variantSessions() string {
	return f.eachVariant(func(r llm.Request) string { return fmt.Sprintf("%q", r.SessionID) })
}

func (f *fixture) variantNotes() string {
	return f.eachVariant(func(r llm.Request) string {
		_, note, _ := strings.Cut(r.Prompt, "[Variant] ")
		note, _, _ = strings.Cut(note, "\n")
		return note
	})
}

func (f *fixture) variantDesigns() string {
	return f.eachVariant(func(r llm.Request) string { return fmt.Sprint(strings.Contains(r.Prompt, designBlock)) })
}

func (f *fixture) versions() string {
	versions, err := f.svc.Versions()
	f.must(err)
	var out []string
	for _, v := range versions {
		label := v.Kind
		if v.Text != "" {
			label += " " + v.Text
		}
		if v.Ref != 0 {
			label += fmt.Sprintf("#%d", v.Ref)
		}
		out = append(out, fmt.Sprintf("%d:%s:%s", v.ID, label, v.Page))
	}
	return strings.Join(out, " ")
}

func (f *fixture) aHTML() string {
	data, err := f.project.Read("a.html")
	f.must(err)
	return string(data)
}

func (f *fixture) assets() string {
	listing, err := f.project.List()
	f.must(err)
	return strings.Join(listing.Assets, " ")
}

// variants 는 고를 안을 "번호:대표 페이지:답변:실패 이유" 로 보인다.
func (f *fixture) variants() string {
	var out []string
	for _, v := range f.svc.Variants() {
		out = append(out, fmt.Sprintf("%d:%s:%s:%s", v.ID, v.Page, v.Reply, v.Error))
	}
	return strings.Join(out, " ")
}

func (f *fixture) undoable() string {
	return fmt.Sprint(!errors.Is(f.svc.Undo("a.html"), history.ErrNothingToUndo))
}

func TestService_Send(t *testing.T) {
	tests := []struct {
		name    string
		before  []step
		during  step
		does    does
		turn    chat.Turn
		look    func(*fixture) string
		want    string
		wantErr error
	}{
		{"provider 의 진행 이벤트를 전달하고 마지막에 끝을 알린다", nil, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).events, "start end", nil},
		{"LLM 이 새로 만든 페이지를 알린다", nil, nil, does{writes: files{"b.html": "b"}}, chat.Turn{Prompt: "b 페이지 만들어"}, (*fixture).events, "start created:b.html end", nil},
		{"provider 가 실패하면 에러를 돌려준다", nil, nil, does{err: errBoom}, chat.Turn{Prompt: "고쳐"}, (*fixture).events, "start", errBoom},
		{"빈 요청은 보내지 않는다", nil, nil, does{}, chat.Turn{Prompt: "  "}, (*fixture).events, "", chat.ErrEmptyPrompt},
		{"요청을 처리하는 동안에는 다른 요청을 받지 않는다", nil, sent("1"), does{}, chat.Turn{Prompt: "2"}, (*fixture).events, "", chat.ErrBusy},
		{"저장한 대화 ID 를 읽지 못하면 보내지 않는다", []step{sent("1"), lockedSession}, nil, does{}, chat.Turn{Prompt: "2"}, (*fixture).events, "", fs.ErrPermission},

		{"현재 페이지와 요청을 프롬프트로 보낸다", []step{sent("준비")}, nil, does{}, chat.Turn{Page: "a.html", Prompt: "더 크게"}, (*fixture).prompt,
			"[Current page] a.html\n[Request] 더 크게", nil},
		{"열린 페이지가 없으면 요청만 보낸다", []step{sent("준비")}, nil, does{}, chat.Turn{Prompt: "랜딩 페이지 만들어줘"}, (*fixture).prompt,
			"[Request] 랜딩 페이지 만들어줘", nil},
		{"선택한 요소의 위치와 HTML 을 함께 보낸다", []step{sent("준비")}, nil, does{},
			chat.Turn{Page: "a.html", Prompt: "더 크게", Selection: &ui.Selection{Selector: "main > button.cta", HTML: `<button class="cta">시작</button>`}}, (*fixture).prompt,
			"[Current page] a.html\n[Selected element] main > button.cta\n<button class=\"cta\">시작</button>\n[Request] 더 크게", nil},
		{"선택한 요소의 HTML 이 길면 앞의 2000자만 보낸다", []step{sent("준비")}, nil, does{},
			chat.Turn{Prompt: "고쳐", Selection: &ui.Selection{Selector: "body", HTML: strings.Repeat("가", 2100)}}, (*fixture).prompt,
			"[Selected element] body\n" + strings.Repeat("가", 2000) + "…\n[Request] 고쳐", nil},
		{"마지막 응답 이후 사용자가 직접 고친 파일을 알린다", []step{sent("1"), edited("a.html", "직접 고침")}, nil, does{}, chat.Turn{Prompt: "2"}, (*fixture).prompt,
			"[Notice] Files the user edited since your last reply: a.html. Re-read them before editing.\n[Request] 2", nil},
		{"사용자가 지운 디자인 파일도 고친 파일로 알린다", []step{sent("1"), removed("design.css")}, nil, does{}, chat.Turn{Prompt: "2"}, (*fixture).prompt,
			"[Notice] Files the user edited since your last reply: design.css. Re-read them before editing.\n[Request] 2", nil},
		{"대화의 첫 요청에는 디자인 시스템 전체를 요청 끝에 붙인다", nil, nil, does{}, chat.Turn{Page: "a.html", Prompt: "고쳐"}, (*fixture).prompt,
			"[Current page] a.html\n" + designBlock + "[Request] 고쳐", nil},
		{"디자인 시스템이 없으면 첫 요청에 없다고 알린다", []step{removed("design.css")}, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).prompt,
			"[Design system] none yet\n[Request] 고쳐", nil},
		{"바뀌지 않은 디자인 시스템은 다시 보내지 않는다", []step{sent("준비")}, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).prompt,
			"[Request] 고쳐", nil},
		{"사용자가 고친 디자인 시스템 파일은 바뀐 내용을 붙인다", []step{sent("준비"), edited("design.css", ":root { --color-primary: blue; }")}, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).prompt,
			"[Notice] Files the user edited since your last reply: design.css. Re-read them before editing.\n[Design system]\n<design.css>\n:root { --color-primary: blue; }\n</design.css>\n[Request] 고쳐", nil},
		{"LLM 이 직접 고친 디자인 시스템은 다시 보내지 않는다", []step{wrote("design.css", ":root { --color-primary: green; }")}, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).prompt,
			"[Request] 고쳐", nil},
		{"provider 가 시작하지 못한 요청 뒤에는 새 대화이므로 디자인 시스템을 다시 붙인다", []step{notStarted}, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).prompt,
			designBlock + "[Request] 고쳐", nil},
		{"서버를 다시 켜면 첫 요청에 디자인 시스템 전체를 다시 붙인다", []step{sent("준비"), restarted}, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).prompt,
			designBlock + "[Request] 고쳐", nil},
		{"사용자가 올린 에셋 목록을 요청마다 알린다", []step{sent("준비"), uploaded("logo.png")}, nil, does{}, chat.Turn{Prompt: "로고 넣어줘"}, (*fixture).prompt,
			"[Assets] assets/logo.png\n[Request] 로고 넣어줘", nil},
		{"system prompt 는 디자인 시스템이 바뀌어도 그대로라 캐시를 깨지 않는다", []step{sent("준비"), edited("design.css", ":root { --color-primary: blue; }")}, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).systemPrompts,
			"1", nil},

		{"hunsu 가 준비한 도구를 요청에 건넨다", nil, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).tools, hunsuTools.URL, nil},
		{"고른 모델로 보낸다", nil, nil, does{}, chat.Turn{Prompt: "고쳐", Model: "slow"}, (*fixture).model, "slow", nil},
		{"모델을 고르지 않으면 provider 의 기본(첫 번째) 모델로 보낸다", nil, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).model, "fast", nil},
		{"첫 응답의 대화를 다음 요청에서 이어간다", []step{sent("1")}, nil, does{}, chat.Turn{Prompt: "2"}, (*fixture).session, "s1", nil},
		{"서버를 다시 켜도 대화를 이어간다", []step{sent("1"), restarted}, nil, does{}, chat.Turn{Prompt: "2"}, (*fixture).session, "s1", nil},
		{"provider 가 바뀌면 다른 provider 의 대화를 잇지 않는다", []step{sent("1"), switchedTo("other")}, nil, does{}, chat.Turn{Prompt: "2"}, (*fixture).session, "", nil},
		{"이어갈 대화를 찾지 못하면 다음 요청은 새 대화로 시작한다", []step{sent("1"), notStarted}, nil, does{}, chat.Turn{Prompt: "2"}, (*fixture).session, "", nil},
		{"이어갈 대화를 찾지 못한 뒤에는 디자인 시스템 전체를 다시 붙인다", []step{sent("1"), notStarted}, nil, does{}, chat.Turn{Prompt: "고쳐"}, (*fixture).prompt,
			designBlock + "[Request] 고쳐", nil},
		{"시작하기 전에 취소한 요청 뒤에도 대화를 이어간다", []step{sent("1"), cancelled}, nil, does{}, chat.Turn{Prompt: "2"}, (*fixture).session, "s1", nil},

		{"요청이 끝나면 요청 내용을 이름으로, 그 전 상태는 '요청 전' 으로 버전을 남긴다", nil, nil, does{writes: files{"a.html": "LLM 이 고침"}}, chat.Turn{Page: "a.html", Prompt: "버튼 둥글게"}, (*fixture).versions,
			"2:request 버튼 둥글게:a.html 1:before-request:a.html", nil},
		{"요청 전에 사용자가 고친 내용은 '요청 전' 버전으로 따로 남는다", []step{wrote("a.html", "LLM 이 고침"), edited("a.html", "직접 고침")}, nil, does{writes: files{"a.html": "다시 고침"}}, chat.Turn{Page: "a.html", Prompt: "2"}, (*fixture).versions,
			"4:request 2:a.html 3:before-request:a.html 2:request 고쳐:a.html 1:before-request:a.html", nil},
		{"실패한 요청은 버전을 남기지 않는다", nil, nil, does{writes: files{"a.html": "반쯤 고침"}, err: errBoom}, chat.Turn{Page: "a.html", Prompt: "고쳐"}, (*fixture).versions,
			"1:before-request:a.html", errBoom},
		{"새로 만든 페이지가 있으면 그 페이지를 버전의 대표 페이지로 쓴다", nil, nil, does{writes: files{"b.html": "b"}}, chat.Turn{Page: "a.html", Prompt: "b 만들어"}, (*fixture).versions,
			"2:request b 만들어:b.html 1:before-request:a.html", nil},
		{"보던 페이지가 없으면 첫 페이지를 대표 페이지로 쓴다", nil, nil, does{writes: files{"a.html": "LLM 이 고침"}}, chat.Turn{Prompt: "고쳐"}, (*fixture).versions,
			"2:request 고쳐:a.html 1:before-request:a.html", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			var err error
			f.call(tt.before, tt.during, tt.does, func() { err = f.svc.Send(context.Background(), tt.turn, f.record) })
			if got := tt.look(f); got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("Send(%+v) = %q, %v; want %q, %v", tt.turn, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestService_SendVariants(t *testing.T) {
	tests := []struct {
		name      string
		before    []step
		during    step
		does      does
		turn      chat.Turn
		count     int
		cancelled bool
		look      func(*fixture) string
		want      string
		wantErr   error
	}{
		{"비교안 진행 이벤트에 안 번호를 붙이고, 모두 끝나면 끝을 알린다", nil, nil, does{}, chat.Turn{Prompt: "둥글게"}, 2, false, (*fixture).variantEvents,
			"0/end 1/start 2/start", nil},
		{"안마다 디자인 파일 복사본에서 실행한다", nil, nil, does{}, chat.Turn{Prompt: "둥글게"}, 2, false, (*fixture).variantDirs,
			"variants/1\nvariants/2", nil},
		{"비교안에는 도구를 건네지 않는다", nil, nil, does{}, chat.Turn{Prompt: "둥글게"}, 2, false, (*fixture).variantTools,
			"<nil>\n<nil>", nil},
		{"비교안은 대화를 잇지 않고 안마다 새 대화로 시작한다", []step{sent("준비")}, nil, does{}, chat.Turn{Prompt: "둥글게"}, 2, false, (*fixture).variantSessions,
			"\"\"\n\"\"", nil},
		{"새 대화이므로 디자인 시스템 전체를 함께 보낸다", []step{sent("준비")}, nil, does{}, chat.Turn{Prompt: "둥글게"}, 2, false, (*fixture).variantDesigns,
			"true\ntrue", nil},
		{"안마다 다른 방향을 붙인다", nil, nil, does{}, chat.Turn{Prompt: "둥글게"}, 3, false, (*fixture).variantNotes,
			"Take 1 of 3. Follow the request as faithfully as possible. Make it clearly different from the other takes.\n" +
				"Take 2 of 3. Solve the same request with bolder color, type and layout. Make it clearly different from the other takes.\n" +
				"Take 3 of 3. Solve the same request in a simpler, more restrained way. Make it clearly different from the other takes.", nil},
		{"비교안은 원본 디자인 파일을 바꾸지 않는다", nil, nil, takes, chat.Turn{Prompt: "둥글게"}, 2, false, (*fixture).aHTML, "a", nil},
		{"안마다 새로 만든 페이지를 대표 페이지로 알려준다", nil, nil, does{writes: files{"b.html": "안 {dir}"}}, chat.Turn{Page: "a.html", Prompt: "b 만들어"}, 2, false, (*fixture).variants,
			"1:b.html:: 2:b.html::", nil},
		{"안마다 답변을 알려준다", nil, nil, does{reply: "안 {dir} 완성"}, chat.Turn{Prompt: "둥글게"}, 2, false, (*fixture).variants,
			"1:a.html:안 1 완성: 2:a.html:안 2 완성:", nil},
		{"실패한 안은 실패 이유를 알려준다", nil, nil, does{failIn: "2"}, chat.Turn{Prompt: "둥글게"}, 2, false, (*fixture).variants,
			"1:a.html:: 2:a.html::안 2 실패", nil},
		{"새 비교안을 만들다 취소하면 이전 비교안도 고를 수 없다", []step{madeVariants(takes)}, nil, does{}, chat.Turn{Prompt: "다시"}, 2, true, (*fixture).variants,
			"", context.Canceled},
		{"2개보다 적게는 만들지 않는다", nil, nil, does{}, chat.Turn{Prompt: "둥글게"}, 1, false, (*fixture).variants, "", chat.ErrVariantCount},
		{"3개보다 많이는 만들지 않는다", nil, nil, does{}, chat.Turn{Prompt: "둥글게"}, 4, false, (*fixture).variants, "", chat.ErrVariantCount},
		{"요청을 처리하는 동안에는 비교안을 만들지 않는다", nil, sent("1"), does{}, chat.Turn{Prompt: "둥글게"}, 2, false, (*fixture).variants, "", chat.ErrBusy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancelled {
				cancel()
			}
			var mu sync.Mutex
			var err error
			f.call(tt.before, tt.during, tt.does, func() {
				err = f.svc.SendVariants(ctx, tt.turn, tt.count, func(e chat.Event) {
					mu.Lock()
					defer mu.Unlock()
					f.record(e)
				})
			})
			if got := tt.look(f); got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("SendVariants(%+v, %d) = %q, %v; want %q, %v", tt.turn, tt.count, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestService_Variants(t *testing.T) {
	tests := []struct {
		name   string
		before []step
		during step
		want   string
	}{
		{"고를 비교안이 없으면 비어 있다", nil, nil, ""},
		{"새 비교안을 만드는 동안에는 지난 안 대신 빈 목록을 막힘 없이 준다", []step{madeVariants(takes)}, madeVariants(takes), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			var got string
			f.call(tt.before, tt.during, does{}, func() { got = f.variants() })
			if got != tt.want {
				t.Errorf("Variants() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestService_ChooseVariant(t *testing.T) {
	tests := []struct {
		name    string
		before  []step
		during  step
		id      int
		look    func(*fixture) string
		want    string
		wantErr error
	}{
		{"고른 안이 지금 상태가 된다", []step{madeVariants(takes)}, nil, 2, (*fixture).aHTML, "안 2", nil},
		{"고르기 전 상태와 고른 안, 나머지 안을 모두 버전으로 남긴다", []step{madeVariants(takes)}, nil, 2, (*fixture).versions,
			"3:chosen 둥글게#2:a.html 2:variant 둥글게#1:a.html 1:before-request:a.html", nil},
		{"고르면 고를 안 목록이 빈다", []step{madeVariants(takes)}, nil, 2, (*fixture).variants, "", nil},
		{"실패한 안은 고를 수 없다", []step{madeVariants(does{failIn: "2"})}, nil, 2, (*fixture).aHTML, "a", history.ErrNoVariant},
		{"고를 비교안이 없으면 고르지 않는다", nil, nil, 1, (*fixture).aHTML, "a", chat.ErrNoVariants},
		{"안을 고르다 실패하면 고르기 전으로 되돌린다", []step{madeVariants(takes), brokeTake(1)}, nil, 2, (*fixture).aHTML, "a", fs.ErrPermission},
		{"안을 고르다 실패해도 다시 고를 수 있다", []step{madeVariants(takes), brokeTake(1), chose(2), fixedTake(1)}, nil, 2, (*fixture).aHTML, "안 2", nil},
		{"요청을 처리하는 동안에는 안을 고르지 않는다", []step{madeVariants(takes)}, sent("1"), 1, (*fixture).aHTML, "a", chat.ErrBusy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			var err error
			f.call(tt.before, tt.during, does{}, func() { err = f.svc.ChooseVariant(tt.id, "a.html") })
			if got := tt.look(f); got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("ChooseVariant(%d) = %q, %v; want %q, %v", tt.id, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestService_DiscardVariants(t *testing.T) {
	tests := []struct {
		name    string
		before  []step
		during  step
		want    string
		wantErr error
	}{
		{"비교안을 버리면 고를 안 목록이 빈다", []step{madeVariants(takes)}, nil, "", nil},
		{"요청을 처리하는 동안에는 비교안을 버리지 않는다", []step{madeVariants(takes)}, sent("1"), "1:a.html:: 2:a.html::", chat.ErrBusy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			var err error
			f.call(tt.before, tt.during, does{}, func() { err = f.svc.DiscardVariants() })
			if got := f.variants(); got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("DiscardVariants() 후 안 = %q, %v; want %q, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestService_Undo(t *testing.T) {
	tests := []struct {
		name    string
		before  []step
		during  step
		look    func(*fixture) string
		want    string
		wantErr error
	}{
		{"마지막 요청 전 상태로 돌린다", []step{wrote("a.html", "LLM 이 고침")}, nil, (*fixture).aHTML, "a", nil},
		{"되돌리기 직전 상태를 버전으로 남긴다", []step{wrote("a.html", "LLM 이 고침"), edited("a.html", "직접 고침")}, nil, (*fixture).versions,
			"3:before-undo:a.html 2:request 고쳐:a.html 1:before-request:a.html", nil},
		{"사용자가 올린 에셋은 남긴다", []step{sent("고쳐"), uploaded("logo.png")}, nil, (*fixture).assets, "assets/logo.png", nil},
		{"복원한 뒤 되돌리면 복원 전으로 돌아간다", []step{wrote("a.html", "LLM 이 고침"), restored(1)}, nil, (*fixture).aHTML, "LLM 이 고침", nil},
		{"안을 고른 뒤 되돌리면 고르기 전으로 돌아간다", []step{madeVariants(takes), chose(1)}, nil, (*fixture).aHTML, "a", nil},
		{"되돌릴 것이 없으면 알린다", nil, nil, (*fixture).aHTML, "a", history.ErrNothingToUndo},
		{"요청을 처리하는 동안에는 되돌리지 않는다", nil, sent("1"), (*fixture).aHTML, "a", chat.ErrBusy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			var err error
			f.call(tt.before, tt.during, does{}, func() { err = f.svc.Undo("a.html") })
			if got := tt.look(f); got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("Undo() = %q, %v; want %q, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestService_Checkpoint(t *testing.T) {
	tests := []struct {
		name    string
		during  step
		want    string
		wantErr error
	}{
		{"지금 상태를 되돌릴 시점으로 남긴다", nil, "true", nil},
		{"요청을 처리하는 동안에는 시점을 남기지 않는다", sent("1"), "true", chat.ErrBusy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			var err error
			f.call(nil, tt.during, does{}, func() { err = f.svc.Checkpoint() })
			if got := f.undoable(); got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("Checkpoint() 후 되돌릴 수 있음 = %s, %v; want %s, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestService_Restore(t *testing.T) {
	tests := []struct {
		name    string
		before  []step
		during  step
		id      int
		look    func(*fixture) string
		want    string
		wantErr error
	}{
		{"복원 전 상태와 복원 결과를 버전으로 남긴다", []step{wrote("a.html", "LLM 이 고침"), edited("a.html", "직접 고침")}, nil, 1, (*fixture).versions,
			"4:restore#1:a.html 3:before-restore:a.html 2:request 고쳐:a.html 1:before-request:a.html", nil},
		{"없는 버전으로는 복원하지 않는다", nil, nil, 9, (*fixture).versions, "", history.ErrNoVersion},
		{"없는 버전으로 복원하려 해도 되돌릴 시점을 남기지 않는다", nil, nil, 9, (*fixture).undoable, "false", history.ErrNoVersion},
		{"요청을 처리하는 동안에는 복원하지 않는다", nil, sent("1"), 1, (*fixture).aHTML, "a", chat.ErrBusy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			var err error
			f.call(tt.before, tt.during, does{}, func() { err = f.svc.Restore(tt.id, "a.html") })
			if got := tt.look(f); got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("Restore(%d) = %q, %v; want %q, %v", tt.id, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestService_SaveVersion(t *testing.T) {
	tests := []struct {
		name         string
		during       step
		want         bool
		wantVersions string
		wantErr      error
	}{
		{"지금 상태를 '버전 저장' 버전으로 남긴다", nil, true, "1:saved:a.html", nil},
		{"요청을 처리하는 동안에는 버전을 남기지 않는다", sent("1"), false, "1:before-request:a.html", chat.ErrBusy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			var got bool
			var err error
			f.call(nil, tt.during, does{}, func() { got, err = f.svc.SaveVersion("a.html") })
			if versions := f.versions(); got != tt.want || versions != tt.wantVersions || !errors.Is(err, tt.wantErr) {
				t.Errorf("SaveVersion() = %v, %v, 버전 %q; want %v, %v, %q", got, err, versions, tt.want, tt.wantErr, tt.wantVersions)
			}
		})
	}
}

func TestService_Status(t *testing.T) {
	tests := []struct {
		name string
		want chat.ProviderStatus
	}{
		{"provider 의 이름과 지금 쓸 수 있는지를 제한 시간 안에 알려준다", chat.ProviderStatus{Provider: "fake", Status: llm.Status{Ready: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := newFixture(t).svc.Status(context.Background()); got != tt.want {
				t.Errorf("Status() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestService_Reset(t *testing.T) {
	tests := []struct {
		name   string
		before []step
		look   func(*fixture) string
		want   string
	}{
		{"새 대화를 시작하면 다음 요청은 대화를 잇지 않는다", []step{sent("1")}, (*fixture).nextSession, ""},
		{"새 대화를 시작하면 다음 요청에 디자인 시스템 전체를 다시 붙인다", []step{sent("1")}, (*fixture).nextPrompt, designBlock + "[Request] 고쳐"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			var err error
			f.call(tt.before, nil, does{}, func() { err = f.svc.Reset() })
			if got := tt.look(f); got != tt.want || err != nil {
				t.Errorf("Reset() 후 %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
