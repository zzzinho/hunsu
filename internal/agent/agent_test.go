package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"hunsu/internal/agent"
	"hunsu/internal/changes"
	"hunsu/internal/mcp"
	"hunsu/internal/screen"
	"hunsu/internal/workspace"
)

const baseCSS = "hunsu-frame { display: flex; }\n"

type files map[string]string

var project = files{
	"INSTRUCTIONS.md":            "# 규칙\n반말로 쓴다.\n",
	"tokens.css":                 ":root{--a:1}\n",
	"components/post-card.html":  "카드",
	"components/react-chip.html": "칩",
	"frames/alert.html":          "알림",
	"frames/broken.html":         "깨짐",
	"frames/dup.html":            "겹침",
	"frames/feed.html":           "피드",
	"frames/home.html":           "홈",
}

// problems 는 drawn 을 그린 화면이 찾은 문제다.
var problems = []screen.Problem{{File: "components/react-chip.html", Message: "없는 토큰"}, {File: "frames/broken.html", Message: "너비가 틀리다"},
	{File: "frames/dup.html", Message: "겹친 이름"}}

// drawn 은 project 를 그린 결과다. broken 은 그리지 못했고 feed 는 아직 그리지 않았다.
var drawn = map[string]*screen.Frame{"alert": {Width: 100, Height: 100, Nodes: []screen.Node{{Path: "bar", Component: "sys-bar"}}}, "broken": nil,
	"dup": {Width: 100, Height: 100, Nodes: []screen.Node{{Path: "chip", Component: "react-chip", Rect: screen.Rect{0, 0, 1, 1}}}}, "home": {Width: 393, Height: 852, Nodes: []screen.Node{
		{Path: "post", Component: "post-card", Rect: screen.Rect{0, 32, 393, 712.5}},
		{Path: "post#caption", Rect: screen.Rect{16, 708, 361, 19}, Text: "노을 \"빨강\"",
			Style: map[string]string{"font-size": "16px", "border": "1px solid rgb(255, 255, 255)", "background-color": "rgba(17, 24, 39, 0.6)"}},
		{Path: "post/title", Rect: screen.Rect{16, 40, 100, 20}, Text: "제목"},
		{Path: "post/react-1", Component: "react-chip", Rect: screen.Rect{16, 655, 43, 24}},
		{Path: "post/react-1#chip", Rect: screen.Rect{16, 655, 43, 24}, Style: map[string]string{"color": "rgb(79, 7, 229)"}},
		{Path: "post/react-1#badge", Hidden: true},
		{Path: "post/react-10", Component: "react-chip", Rect: screen.Rect{63, 655, 43, 24}},
	}}}

func TestTools(t *testing.T) {
	var got []string
	for _, tool := range open(t, project).tools {
		got = append(got, tool.Name)
	}
	if want := []string{"guide", "selection", "read", "inspect", "apply", "undo"}; !reflect.DeepEqual(got, want) {
		t.Errorf("도구 = %q, want %q", got, want)
	}
}

func TestGuide(t *testing.T) {
	tests := []struct {
		name    string
		project files
		want    string
	}{
		{"프로젝트의 지침을 맨 앞에 준다", project, "=== INSTRUCTIONS.md (rules of this project) ===\n# 규칙\n반말로 쓴다.\n\n# hunsu file format\n"},
		{"지침이 없으면 없다고 한다", files{}, "=== INSTRUCTIONS.md (rules of this project) ===\n(this project has none)\n"},
		{"렌더러의 기본 CSS 를 그대로 끼워 넣는다", project, "```css\nhunsu-frame { display: flex; }\n```\n"},
		{"파일 이름을 모두 준다", project, "=== Files ===\nINSTRUCTIONS.md\ntokens.css\ncomponents/post-card.html\ncomponents/react-chip.html\nframes/alert.html\nframes/broken.html\nframes/dup.html\nframes/feed.html\nframes/home.html\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := open(t, tt.project).call(t, "guide", `{}`)
			if err != nil || !strings.Contains(got, tt.want) {
				t.Errorf("guide = %q, %v; want %q 포함", got, err, tt.want)
			}
		})
	}
}

func TestGuide_형식_설명은_실제_기본_CSS_를_넣어도_3000자를_넘지_않는다(t *testing.T) {
	css, err := os.ReadFile("../../studio/frame.css")
	if err != nil {
		t.Fatal(err)
	}
	p := open(t, files{})
	p.tools = agent.Tools(p.ws, p.log, p.screen, string(css))
	got, err := p.call(t, "guide", `{}`)
	if n := utf8.RuneCountInString(got); err != nil || n > 3000 {
		t.Errorf("빈 프로젝트의 guide = %d 자, %v; want 3000자 이하", n, err)
	}
}

func TestSelection(t *testing.T) {
	const measured = "measured (path  x,y width×height  <component>  \"text\"  style; CSS px, from the frame's top left before any scrolling):\n"
	tests := []struct {
		name     string
		selected string
		seq      int
		frames   map[string]*screen.Frame
		want     string
		wantErr  string
	}{
		{"컴포넌트 안의 노드는 그 노드를 그리는 컴포넌트부터 원본 파일을 준다", "home:post/react-1#chip", 0, drawn,
			"address: home:post/react-1#chip\n" +
				"components, outer to inner: post-card (post) > react-chip (post/react-1)\n" +
				"files:\n- components/react-chip.html (draws this element)\n- components/post-card.html (contains it)\n- frames/home.html (places the instances and sets their attributes)\n" +
				"problems in these files:\n- components/react-chip.html: 없는 토큰\n" +
				"frames using react-chip: dup, home\nframes that could not be drawn: broken\nframes not measured yet: feed\n" +
				measured + "post/react-1#chip  16,655 43×24  color:#4f07e5\n", ""},
		{"인스턴스 자신도 그 컴포넌트가 그린다", "home:post", 0, drawn,
			"address: home:post\ncomponents, outer to inner: post-card (post)\n" +
				"files:\n- components/post-card.html (draws this element)\n- frames/home.html (places the instances and sets their attributes)\n" +
				"frames using post-card: home\nframes that could not be drawn: broken\nframes not measured yet: feed\n" +
				measured + "post  0,32 393×712.5  <post-card>\n", ""},
		{"프레임이 컴포넌트에 끼운 요소는 컴포넌트가 그린다고 하지 않는다", "home:post/title", 0, drawn,
			"address: home:post/title\ncomponents, outer to inner: post-card (post)\n" +
				"files:\n- components/post-card.html (contains it)\n- frames/home.html (places the instances and sets their attributes)\n" +
				"frames using post-card: home\nframes that could not be drawn: broken\nframes not measured yet: feed\n" +
				measured + "post/title  16,40 100×20  \"제목\"\n", ""},
		{"프레임 자체를 가리킨다", "home:", 0, drawn,
			"address: home:\ncomponents, outer to inner: none\nfiles:\n- frames/home.html (places the instances and sets their attributes)\n" +
				measured + "the whole frame, 393×852\n", ""},
		{"잰 뒤에 바뀌었으면 오래된 값이라고 한다", "home:gone", 2, drawn,
			"address: home:gone\ncomponents, outer to inner: none\nfiles:\n- frames/home.html (places the instances and sets their attributes)\n" +
				measured + "Old values: measured at seq 0, but the project is at seq 2.\nthis element is not in the last drawing. It may be gone\n", ""},
		{"그리지 못한 프레임은 옛 값 대신 그 파일의 문제를 준다", "broken:post", 0, drawn,
			"address: broken:post\ncomponent: unknown\nfiles:\n- frames/broken.html\n" +
				"problems in these files:\n- frames/broken.html: 너비가 틀리다\n" +
				"measured: unknown, this frame could not be drawn\n", ""},
		{"답이 이름 댄 파일의 문제만 함께 준다", "dup:chip", 0, drawn,
			"address: dup:chip\ncomponents, outer to inner: react-chip (chip)\n" +
				"files:\n- components/react-chip.html (draws this element)\n- frames/dup.html (places the instances and sets their attributes)\n" +
				"problems in these files:\n- components/react-chip.html: 없는 토큰\n- frames/dup.html: 겹친 이름\n" +
				"frames using react-chip: dup, home\nframes that could not be drawn: broken\nframes not measured yet: feed\n" +
				measured + "chip  0,0 1×1  <react-chip>\n", ""},
		{"보고가 없으면 컴포넌트를 모른다고 한다", "home:post", 0, nil,
			"address: home:post\ncomponent: unknown\nfiles:\n- frames/home.html\nmeasured: unknown, this frame is not measured yet. Ask the user to open or reload the hunsu screen\n", ""},
		{"가리킨 것이 없으면 화면에서 클릭하게 하라고 한다", "", 0, drawn, "", "nothing is selected. Ask the user to click the element on the hunsu screen"},
		{"가리킨 프레임이 지워졌으면 다시 클릭하게 하라고 한다", "old:post", 0, drawn, "", "old:post: there is no such frame in the project. Ask the user to click again"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := open(t, project)
			defer p.screen.Connect().Close()
			p.draw(t, tt.frames)
			p.change(t, tt.seq)
			if tt.selected != "" {
				a, err := screen.ParseAddress(tt.selected)
				if err != nil {
					t.Fatal(err)
				}
				p.screen.Select(&a)
			}
			got, err := p.call(t, "selection", `{}`)
			if got != tt.want || message(err) != tt.wantErr {
				t.Errorf("selection = %q, %q\nwant %q, %q", got, message(err), tt.want, tt.wantErr)
			}
		})
	}
}

func TestSelection_열린_화면이_없으면_앞서_고른_것이라고_한다(t *testing.T) {
	const earlier = "no hunsu screen is open now. The user selected this earlier\n"
	tests := []struct {
		name string
		open bool
		want bool
	}{
		{"화면이 열려 있으면 말하지 않는다", true, false},
		{"화면이 모두 닫혔으면 말한다", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := open(t, project)
			a, err := screen.ParseAddress("home:post")
			if err != nil {
				t.Fatal(err)
			}
			p.screen.Select(&a)
			c := p.screen.Connect()
			defer c.Close()
			if !tt.open {
				c.Close()
			}
			got, err := p.call(t, "selection", `{}`)
			if err != nil || strings.Contains(got, earlier) != tt.want {
				t.Errorf("selection = %q, %v; want %q 포함 %v", got, err, earlier, tt.want)
			}
		})
	}
}

func TestInspect(t *testing.T) {
	const header = "frame home 393×852. Each line: path  x,y width×height  <component>  \"text\"  style (CSS px, from the frame's top left before any scrolling)\n"
	const (
		post    = "post  0,32 393×712.5  <post-card>\n"
		caption = "post#caption  16,708 361×19  \"노을 \\\"빨강\\\"\"  background-color:rgba(17, 24, 39, 0.6); border:1px solid #ffffff; font-size:16px\n"
		title   = "post/title  16,40 100×20  \"제목\"\n"
		react1  = "post/react-1  16,655 43×24  <react-chip>\npost/react-1#chip  16,655 43×24  color:#4f07e5\npost/react-1#badge  hidden\n"
		react10 = "post/react-10  63,655 43×24  <react-chip>\n"
	)
	tests := []struct {
		name    string
		address string
		seq     int
		want    string
		wantErr string
	}{
		{"요소와 그 아래를 한 줄에 하나씩 준다", "home:post/react-1", 0, header + react1, ""},
		{"프레임 주소면 프레임 전체를 준다", "home:", 0, header + post + caption + title + react1 + react10, ""},
		{"잰 뒤에 바뀌었으면 오래된 값이라고 한다", "home:post/title", 1, "Old values: measured at seq 0, but the project is at seq 1.\n" + header + title, ""},
		{"그려지지 않은 요소는 없다고 한다", "home:none", 0, "", "no element with this address was drawn. Inspect the frame to see the addresses"},
		{"요소가 없고 잰 뒤에 바뀌었으면 그것도 알린다", "home:none", 1, "", "Old values: measured at seq 0, but the project is at seq 1.\nno element with this address was drawn. Inspect the frame to see the addresses"},
		{"아직 재지 않은 프레임은 화면을 열게 하라고 한다", "feed:", 0, "", "this frame is not measured yet. Ask the user to open or reload the hunsu screen"},
		{"그리지 못한 프레임은 옛 값 대신 그 파일의 문제를 준다", "broken:post", 0, "", "this frame could not be drawn. Fix its problems:\n- frames/broken.html: 너비가 틀리다"},
		{"없는 프레임은 거부한다", "none:", 0, "", "there is no such frame in the project"},
		{"주소가 아닌 글은 거부한다", "chip", 0, "", `not an element address: "chip"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := open(t, project)
			p.draw(t, drawn)
			p.change(t, tt.seq)
			got, err := p.call(t, "inspect", `{"address": "`+tt.address+`"}`)
			if got != tt.want || message(err) != tt.wantErr {
				t.Errorf("inspect(%q) = %q, %q\nwant %q, %q", tt.address, got, message(err), tt.want, tt.wantErr)
			}
		})
	}
}

func TestRead(t *testing.T) {
	tests := []struct {
		name    string
		paths   []string
		want    string
		wantErr string
	}{
		{"파일마다 경로와 rev 와 내용을 준다", []string{"tokens.css", "components/react-chip.html"},
			"=== tokens.css (rev " + rev(":root{--a:1}\n") + ") ===\n:root{--a:1}\n=== components/react-chip.html (rev " + rev("칩") + ") ===\n칩\n", ""},
		{"읽지 못한 파일은 이유를 적고 나머지를 준다", []string{"frames/none.html", ".env", "frames/home.html"},
			"=== frames/none.html: project file not found ===\n=== .env: not a project file name ===\n=== frames/home.html (rev " + rev("홈") + ") ===\n홈\n", ""},
		{"경로가 없으면 거부한다", []string{}, "", "give 1 to 20 paths"},
		{"20개를 넘으면 거부한다", make([]string, 21), "", "give 1 to 20 paths"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args, _ := json.Marshal(map[string]any{"paths": tt.paths})
			got, err := open(t, project).call(t, "read", string(args))
			if got != tt.want || message(err) != tt.wantErr {
				t.Errorf("read(%q) = %q, %q\nwant %q, %q", tt.paths, got, message(err), tt.want, tt.wantErr)
			}
		})
	}
}

func TestApply(t *testing.T) {
	const notChecked = "Not checked: no hunsu screen is open."
	chipRev, shape := rev("칩"), "give exactly one of: old and new, content (with rev if the file exists), or delete: true with rev"
	tests := []struct {
		name     string
		args     string
		want     string
		wantErr  string
		wantChip string
	}{
		{"글을 바꾸고 새 rev 를 준다", `{"note": "키운다", "edits": [{"path": "components/react-chip.html", "old": "칩", "new": "큰 칩"}]}`,
			"Applied as seq 1.\ncomponents/react-chip.html rev " + rev("큰 칩") + "\n" + notChecked, "", "큰 칩"},
		{"new 가 빈 글이면 old 를 지운다", `{"note": "지운다", "edits": [{"path": "components/react-chip.html", "old": "칩", "new": ""}]}`,
			"Applied as seq 1.\ncomponents/react-chip.html rev " + rev("") + "\n" + notChecked, "", ""},
		{"파일 전체를 바꾸고 새 파일을 만든다", `{"note": "바꾼다", "edits": [{"path": "components/react-chip.html", "content": "새 칩", "rev": "` + chipRev + `"}, {"path": "frames/new.html", "content": "새"}]}`,
			"Applied as seq 1.\ncomponents/react-chip.html rev " + rev("새 칩") + "\nframes/new.html rev " + rev("새") + "\n" + notChecked, "", "새 칩"},
		{"파일을 지운다", `{"note": "지운다", "edits": [{"path": "components/react-chip.html", "delete": true, "rev": "` + chipRev + `"}]}`,
			"Applied as seq 1.\ncomponents/react-chip.html deleted\n" + notChecked, "", "(없음)"},

		{"맞지 않는 항목이 있으면 몇 번째가 왜 안 되는지 답한다", `{"note": "바꾼다", "edits": [{"path": "components/react-chip.html", "old": "칩", "new": "x"}, {"path": "tokens.css", "old": "없는 글", "new": ""}]}`,
			"", "nothing changed. edit 2 (tokens.css): the old text is not in the file. Read the file again and copy the text exactly", "칩"},
		{"프로젝트 파일이 아닌 경로는 거부한다", `{"note": "만든다", "edits": [{"path": "../x.html", "content": ""}]}`, "", "nothing changed. edit 1 (../x.html): not a project file name", "칩"},
		{"고치는 방법이 없으면 거부한다", `{"note": "?", "edits": [{"path": "tokens.css", "old": ":root"}]}`, "", "nothing changed. edit 1 (tokens.css): " + shape, "칩"},
		{"고치는 방법이 둘이면 거부한다", `{"note": "?", "edits": [{"path": "components/react-chip.html", "content": "", "delete": true, "rev": "` + chipRev + `"}]}`, "", "nothing changed. edit 1 (components/react-chip.html): " + shape, "칩"},
		{"모르는 인자는 무시하지 않고 거부한다", `{"note": "?", "edits": [{"path": "tokens.css", "old": ":root", "new": "", "all": true}]}`, "", `nothing changed. json: unknown field "all"`, "칩"},
		{"무엇을 바꾸는지 적지 않으면 거부한다", `{"note": " ", "edits": [{"path": "components/react-chip.html", "old": "칩", "new": "x"}]}`, "", "nothing changed. give a note: one short sentence about what changes, for the user", "칩"},
		{"고칠 것이 없으면 거부한다", `{"note": "?", "edits": []}`, "", "nothing changed. give at least one edit", "칩"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := open(t, project)
			got, err := p.call(t, "apply", tt.args)
			if got != tt.want || message(err) != tt.wantErr {
				t.Errorf("apply = %q, %q\nwant %q, %q", got, message(err), tt.want, tt.wantErr)
			}
			if chip := p.content(t, "components/react-chip.html"); chip != tt.wantChip {
				t.Errorf("칩 파일 = %q, want %q", chip, tt.wantChip)
			}
		})
	}
}

func TestApply_화면이_그린_뒤의_문제를_함께_답한다(t *testing.T) {
	tests := []struct {
		name     string
		draws    bool
		problems []screen.Problem
		want     string
		wantTook time.Duration
	}{
		{"문제가 없으면 없다고 한다", true, nil, "Rendered. No problems.", time.Second},
		{"문제가 있어도 수정은 남긴다고 알린다", true, []screen.Problem{{File: "frames/home.html", Message: "없는 상태"}, {File: "tokens.css", Message: "없는 토큰"}},
			"Rendered with problems. The change stays applied.\n- frames/home.html: 없는 상태\n- tokens.css: 없는 토큰", time.Second},
		{"화면이 5초 안에 알리지 않으면 확인하지 못했다고 한다", false, nil, "Not checked: the open hunsu screen did not report within 5s.", 5 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := open(t, project)
				p.draw(t, drawn)
				c := p.screen.Connect()
				defer c.Close()
				<-c.Changes()
				if tt.draws {
					go func() {
						now := <-c.Changes()
						time.Sleep(time.Second)
						p.screen.Report(screen.Report{Seq: now.Seq, Problems: tt.problems}, nil)
					}()
				}
				start := time.Now()
				got, err := p.call(t, "apply", `{"note": "키운다", "edits": [{"path": "tokens.css", "old": "1", "new": "2"}]}`)
				want := "Applied as seq 1.\ntokens.css rev " + rev(":root{--a:2}\n") + "\n" + tt.want
				if took := time.Since(start); err != nil || got != want || took != tt.wantTook {
					t.Errorf("apply = %q, %v, %v 뒤\nwant %q, %v 뒤", got, err, took, want, tt.wantTook)
				}
			})
		})
	}
}

func TestApply_앞의_수정을_되돌리지_못했으면_바뀐_것이_없다고_하지_않는다(t *testing.T) {
	const left = "a change stopped halfway and hunsu could not roll it back. Not rolled back: components/react-chip.html. " +
		"The other files are as before that change. hunsu tries again on the next apply or undo, and when it starts; it does not start until this works. Tell the user. Cause: "
	for _, tool := range []struct{ name, args string }{
		{"apply", `{"note": "키운다", "edits": [{"path": "tokens.css", "old": "1", "new": "2"}]}`},
		{"undo", `{}`},
	} {
		t.Run(tool.name, func(t *testing.T) {
			p := open(t, project)
			edit := `{"note": "키운다", "edits": [{"path": "components/react-chip.html", "old": "칩", "new": "큰 칩"}]}`
			if _, err := p.call(t, "apply", edit); err != nil {
				t.Fatal(err)
			}
			records := filepath.Join(p.dir, ".hunsu", "changes")
			if err := os.Rename(filepath.Join(records, "000001.json"), filepath.Join(records, "pending.json")); err != nil {
				t.Fatal(err)
			}
			components := filepath.Join(p.dir, "components")
			t.Cleanup(func() { os.Chmod(components, 0o755) })
			if err := os.Chmod(components, 0o555); err != nil {
				t.Fatal(err)
			}
			if _, err := p.call(t, tool.name, tool.args); !strings.HasPrefix(message(err), left) {
				t.Errorf("%s error = %q\nwant %q …", tool.name, message(err), left)
			}
		})
	}
}

func TestUndo(t *testing.T) {
	tests := []struct {
		name    string
		changes int
		undone  int
		want    string
		wantErr string
	}{
		{"가장 최근의 수정을 되돌리고 무엇을 되돌렸는지 답한다", 2, 0,
			"Undid seq 2: 2번째\nThe project is now at seq 3.\ntokens.css rev " + rev(":root{--a:11}\n") + "\nNot checked: no hunsu screen is open.", ""},
		{"다시 부르면 그 앞의 수정을 되돌린다", 2, 1,
			"Undid seq 1: 1번째\nThe project is now at seq 4.\ntokens.css rev " + rev(":root{--a:1}\n") + "\nNot checked: no hunsu screen is open.", ""},
		{"되돌릴 것이 없으면 없다고 한다", 1, 1, "", "there is no change to undo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := open(t, project)
			p.change(t, tt.changes)
			for range tt.undone {
				if _, err := p.call(t, "undo", `{}`); err != nil {
					t.Fatal(err)
				}
			}
			got, err := p.call(t, "undo", `{}`)
			if got != tt.want || message(err) != tt.wantErr {
				t.Errorf("undo = %q, %q\nwant %q, %q", got, message(err), tt.want, tt.wantErr)
			}
		})
	}
}

type opened struct {
	dir    string
	ws     *workspace.Workspace
	log    *changes.Log
	screen *screen.Screen
	tools  []mcp.Tool
}

func open(t *testing.T, content files) opened {
	t.Helper()
	dir := t.TempDir()
	for name, data := range content {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	s := screen.New()
	log, err := changes.Open(ws, s.Changed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	return opened{dir: dir, ws: ws, log: log, screen: s, tools: agent.Tools(ws, log, s, baseCSS)}
}

func (p opened) call(t *testing.T, name, args string) (string, error) {
	t.Helper()
	for _, tool := range p.tools {
		if tool.Name == name {
			result, err := tool.Call(context.Background(), json.RawMessage(args))
			return result.Text, err
		}
	}
	t.Fatalf("도구 %s 가 없다", name)
	return "", nil
}

func (p opened) draw(t *testing.T, frames map[string]*screen.Frame) {
	t.Helper()
	if frames == nil {
		return
	}
	if err := p.screen.Report(screen.Report{Frames: frames, Problems: problems}, []string{"alert", "broken", "dup", "feed", "home"}); err != nil {
		t.Fatal(err)
	}
}

// change 는 tokens.css 를 n 번 고친다. 고칠 때마다 1 이 하나 늘어난다.
func (p opened) change(t *testing.T, n int) {
	t.Helper()
	for i := range n {
		f, err := workspace.ParsePath("tokens.css")
		if err != nil {
			t.Fatal(err)
		}
		note := string(rune('1'+i)) + "번째"
		if _, err := p.log.Apply(changes.User, note, []changes.Edit{changes.Replace{File: f, Old: "--a:", New: "--a:1"}}); err != nil {
			t.Fatal(err)
		}
	}
}

func (p opened) content(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(p.dir, path))
	if errors.Is(err, os.ErrNotExist) {
		return "(없음)"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func rev(content string) string { return workspace.Rev([]byte(content)) }

func message(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
