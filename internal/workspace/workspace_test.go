package workspace_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"hunsu/internal/workspace"
)

func TestParsePath(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		wantKind workspace.Kind
		wantName string
		wantErr  error
	}{
		{"지침 문서를 가리킨다", "INSTRUCTIONS.md", workspace.Instructions, "", nil},
		{"토큰 파일을 가리킨다", "tokens.css", workspace.Tokens, "", nil},
		{"컴포넌트 파일을 이름으로 가리킨다", "components/post-card.html", workspace.Component, "post-card", nil},
		{"컴포넌트 이름에 숫자와 - 여러 개를 쓸 수 있다", "components/h2-title-x.html", workspace.Component, "h2-title-x", nil},
		{"프레임 파일을 이름으로 가리킨다", "frames/01-fresh.html", workspace.Frame, "01-fresh", nil},
		{"프레임 이름에는 - 가 없어도 된다", "frames/home.html", workspace.Frame, "home", nil},
		{"- 가 없는 컴포넌트 이름은 거부한다 (custom element 태그가 될 수 없다)", "components/card.html", 0, "", workspace.ErrInvalidName},
		{"숫자로 시작하는 컴포넌트 이름은 거부한다", "components/1-card.html", 0, "", workspace.ErrInvalidName},
		{"대문자가 든 이름은 거부한다", "frames/Home.html", 0, "", workspace.ErrInvalidName},
		{"숨김 파일은 거부한다", "frames/.home.html", 0, "", workspace.ErrInvalidName},
		{".html 이 아닌 파일은 거부한다", "frames/home.css", 0, "", workspace.ErrInvalidName},
		{"하위 폴더는 거부한다", "frames/a/home.html", 0, "", workspace.ErrInvalidName},
		{"폴더 밖 경로는 거부한다", "../tokens.css", 0, "", workspace.ErrInvalidName},
		{"모르는 파일은 거부한다", "README.md", 0, "", workspace.ErrInvalidName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := workspace.ParsePath(tt.path)
			if !errors.Is(err, tt.wantErr) || f.Kind() != tt.wantKind || f.Name() != tt.wantName {
				t.Errorf("ParsePath(%q) = %v %q, %v; want %v %q, %v", tt.path, f.Kind(), f.Name(), err, tt.wantKind, tt.wantName, tt.wantErr)
			}
			if err == nil && f.Path() != tt.path {
				t.Errorf("ParsePath(%q).Path() = %q", tt.path, f.Path())
			}
		})
	}
}

func TestOpen(t *testing.T) {
	tests := []struct {
		name    string
		dir     func(t *testing.T) string
		wantErr error
	}{
		{"있는 폴더를 연다", func(t *testing.T) string { return t.TempDir() }, nil},
		{"없는 폴더는 만들지 않고 거부한다", func(t *testing.T) string { return filepath.Join(t.TempDir(), "none") }, os.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tt.dir(t)
			w, err := workspace.Open(dir)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Open(%q) error = %v, want %v", dir, err, tt.wantErr)
			}
			if err == nil {
				w.Close()
			}
		})
	}
}

func TestIndex(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  workspace.Index
	}{
		{"컴포넌트와 프레임 이름을 정렬해 보이고 지침·토큰이 있는지 알린다", map[string]string{
			"INSTRUCTIONS.md":            "지침",
			"tokens.css":                 ":root{}",
			"components/text-label.html": "",
			"components/app-button.html": "",
			"frames/home.html":           "",
		}, workspace.Index{Instructions: true, Tokens: true, Components: []string{"app-button", "text-label"}, Frames: []string{"home"}}},
		{"빈 폴더는 빈 목록이다", map[string]string{}, workspace.Index{Components: []string{}, Frames: []string{}}},
		{"숨김 파일, 규칙에 맞지 않는 이름, 하위 폴더, 심볼릭 링크는 목록에서 뺀다", map[string]string{
			"components/.draft-card.html": "",
			"components/card.html":        "",
			"components/app-card.css":     "",
			"components/sub-dir/x.html":   "",
			"frames/home_page.html":       "",
			"frames/leak.html":            outsideLink,
			"frames/home.html":            "",
		}, workspace.Index{Components: []string{}, Frames: []string{"home"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := openWith(t, tt.files)
			got, err := w.Index()
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Index() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestIndex_Paths(t *testing.T) {
	tests := []struct {
		name  string
		index workspace.Index
		want  []string
	}{
		{"있는 파일의 경로를 지침, 토큰, 컴포넌트, 프레임 순으로 준다", workspace.Index{Instructions: true, Tokens: true, Components: []string{"app-button"}, Frames: []string{"home"}},
			[]string{"INSTRUCTIONS.md", "tokens.css", "components/app-button.html", "frames/home.html"}},
		{"없는 지침과 토큰은 뺀다", workspace.Index{Frames: []string{"home"}}, []string{"frames/home.html"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.index.Paths(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Paths() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRead(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		want    string
		wantErr error
	}{
		{"컴포넌트 파일의 원문을 읽는다", "components/app-button.html", "<template>버튼</template>", nil},
		{"토큰 파일의 원문을 읽는다", "tokens.css", ":root{}", nil},
		{"없는 파일은 없다고 알린다", "frames/none.html", "", workspace.ErrNotFound},
		{"폴더 밖을 가리키는 심볼릭 링크는 따라가지 않는다", "frames/leak.html", "", workspace.ErrUnreadable},
		{"폴더 안의 다른 파일을 가리키는 심볼릭 링크도 따라가지 않는다", "frames/alias.html", "", workspace.ErrUnreadable},
	}
	w := openWith(t, map[string]string{
		"components/app-button.html": "<template>버튼</template>",
		"tokens.css":                 ":root{}",
		"frames/leak.html":           outsideLink,
		"frames/alias.html":          insideLink,
	})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.Read(parse(t, tt.path))
			if !errors.Is(err, tt.wantErr) || string(got) != tt.want {
				t.Errorf("Read(%q) = %q, %v; want %q, %v", tt.path, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

// 내용으로 주면 심볼릭 링크를 만든다. outsideLink 는 폴더 밖 파일을, insideLink 는 폴더의 tokens.css 를, folderLink 는 프로젝트 폴더를 가리킨다.
const (
	outsideLink = "\x00outside"
	insideLink  = "\x00inside"
	folderLink  = "\x00folder"
)

func writeOrLink(t *testing.T, path, content string) error {
	t.Helper()
	switch content {
	case insideLink:
		return os.Symlink("../tokens.css", path)
	case folderLink:
		return os.Symlink(".", path)
	case outsideLink:
	default:
		return os.WriteFile(path, []byte(content), 0o644)
	}
	outside := filepath.Join(t.TempDir(), "secret.html")
	if err := os.WriteFile(outside, []byte("비밀"), 0o644); err != nil {
		return err
	}
	return os.Symlink(outside, path)
}

func openWith(t *testing.T, files map[string]string) *workspace.Workspace {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writeOrLink(t, path, content); err != nil {
			t.Fatal(err)
		}
	}
	w, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return w
}

func TestWrite(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		path    string
		want    string
		wantErr error
	}{
		{"있는 파일의 내용을 바꾼다", map[string]string{"tokens.css": ":root{}"}, "tokens.css", "새 내용", nil},
		{"폴더가 없으면 만들고 새 파일을 쓴다", nil, "components/app-button.html", "새 내용", nil},
		{"쓰다 죽어 남은 임시 파일이 있어도 쓴다", map[string]string{"frames/.home.html.tmp": "반쯤"}, "frames/home.html", "새 내용", nil},
		{"심볼릭 링크인 파일은 바꾸지 않는다", map[string]string{"frames/leak.html": outsideLink}, "frames/leak.html", "", workspace.ErrUnreadable},
		{"폴더가 심볼릭 링크면 그 안에 쓰지 않는다", map[string]string{"tokens.css": ":root{}", "frames": folderLink}, "frames/home.html", "", workspace.ErrUnreadable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := openWith(t, tt.files)
			f := parse(t, tt.path)
			err := w.Write(f, []byte("새 내용"))
			got, _ := w.Read(f)
			if !errors.Is(err, tt.wantErr) || string(got) != tt.want {
				t.Errorf("Write(%q) error = %v, 내용 %q; want %v, %q", tt.path, err, got, tt.wantErr, tt.want)
			}
		})
	}
}

func TestRemove(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		wantErr error
	}{
		{"파일을 지운다", "frames/home.html", nil},
		{"없는 파일은 없다고 알린다", "frames/none.html", workspace.ErrNotFound},
		{"심볼릭 링크는 지우지 않는다", "frames/leak.html", workspace.ErrUnreadable},
	}
	w := openWith(t, map[string]string{"frames/home.html": "", "frames/leak.html": outsideLink})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := parse(t, tt.path)
			err := w.Remove(f)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Remove(%q) error = %v, want %v", tt.path, err, tt.wantErr)
			}
			if _, err := w.Read(f); tt.wantErr == nil && !errors.Is(err, workspace.ErrNotFound) {
				t.Errorf("지운 뒤 Read(%q) error = %v", tt.path, err)
			}
		})
	}
}

func TestRev(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"내용의 sha256 앞 12자리다", "abc", "ba7816bf8f01"},
		{"빈 파일에도 rev 가 있다", "", "e3b0c44298fc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := workspace.Rev([]byte(tt.content)); got != tt.want {
				t.Errorf("Rev(%q) = %q, want %q", tt.content, got, tt.want)
			}
		})
	}
}

func TestStateDir(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		wantErr error
	}{
		{"없으면 만들어 연다", nil, nil},
		{"있으면 그대로 연다", map[string]string{".hunsu/x": ""}, nil},
		{"심볼릭 링크면 거부한다", map[string]string{"tokens.css": "", ".hunsu": folderLink}, workspace.ErrUnreadable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state, err := openWith(t, tt.files).StateDir()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("StateDir() error = %v, want %v", err, tt.wantErr)
			}
			if err == nil {
				state.Close()
			}
		})
	}
}

func parse(t *testing.T, path string) workspace.File {
	t.Helper()
	f, err := workspace.ParsePath(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
