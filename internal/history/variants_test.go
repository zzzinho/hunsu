package history_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"hunsu/internal/history"
	"hunsu/internal/project"
	"hunsu/internal/project/projecttest"
)

// newVariants 는 디자인 파일이 a.html("원본") 하나이고 에셋이 하나 있는 폴더에서 비교안 복사본 prepared 개를 만든다.
func newVariants(t *testing.T, prepared int) (*project.Project, *history.Variants, []string) {
	t.Helper()
	p, _ := projecttest.New(t, map[string]string{"a.html": "원본", "assets/logo.png": "logo"})
	v, err := history.NewVariants(p)
	must(t, err)
	dirs, err := v.Prepare(prepared)
	must(t, err)
	return p, v, dirs
}

// writeAll 은 폴더 dir 에 파일을 쓴다. 비교안을 만드는 LLM 처럼 복사본을 직접 고친다.
func writeAll(t *testing.T, dir string, contents files) {
	t.Helper()
	for name, body := range contents {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
	}
}

// folderFiles 는 dir 바로 아래의 숨기지 않은 파일과 내용이다. 디자인 파일이 아닌 것도 담는다.
func folderFiles(t *testing.T, dir string) files {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	must(t, err)
	got := files{}
	for _, e := range entries {
		if e.IsDir() || e.Name()[0] == '.' {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		must(t, err)
		got[e.Name()] = string(data)
	}
	return got
}

// copies 는 .hunsu/variants/ 아래 안 번호마다의 파일이다.
func copies(t *testing.T, p *project.Project) map[string]files {
	t.Helper()
	entries, err := os.ReadDir(p.StatePath("variants"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	must(t, err)
	got := map[string]files{}
	for _, e := range entries {
		got[e.Name()] = folderFiles(t, p.StatePath("variants", e.Name()))
	}
	return got
}

func TestVariants_Prepare(t *testing.T) {
	tests := []struct {
		name     string
		prepared int
		n        int
		want     map[string]files
	}{
		{"비교안 수만큼 지금 디자인 파일의 복사본을 만든다", 0, 2, map[string]files{"1": {"a.html": "원본"}, "2": {"a.html": "원본"}}},
		{"다시 만들면 지난 비교안은 지운다", 3, 1, map[string]files{"1": {"a.html": "원본"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, v, _ := newVariants(t, tt.prepared)
			_, err := v.Prepare(tt.n)
			must(t, err)
			if got := copies(t, p); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Prepare(%d) 후 복사본 = %v, want %v", tt.n, got, tt.want)
			}
		})
	}
}

func TestVariants_Pages(t *testing.T) {
	tests := []struct {
		name  string
		added files
		want  []string
	}{
		{"안의 페이지를 이름순으로 알려준다", files{"b.html": "새 페이지"}, []string{"a.html", "b.html"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, v, dirs := newVariants(t, 1)
			writeAll(t, dirs[0], tt.added)
			got, err := v.Pages(1)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Pages(1) = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestVariants_Apply(t *testing.T) {
	tests := []struct {
		name    string
		variant files
		now     files
		id      int
		want    files
		wantErr error
	}{
		{"디자인 파일을 안의 내용으로 바꾼다", files{"a.html": "안 2"}, files{"a.html": "원본"}, 2, files{"a.html": "안 2"}, nil},
		{"안에 없는 페이지는 지운다", nil, files{"a.html": "원본", "c.html": "나중에 생김"}, 2, files{"a.html": "원본"}, nil},
		{"안 속의 디자인 파일이 아닌 파일은 적용하지 않는다", files{"notes.txt": "메모"}, files{"a.html": "원본"}, 2, files{"a.html": "원본"}, nil},
		{"없는 안은 적용하지 않는다", nil, files{"a.html": "지금"}, 3, files{"a.html": "지금"}, history.ErrNoVariant},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, v, dirs := newVariants(t, 2)
			writeAll(t, dirs[1], tt.variant)
			setFiles(t, p, tt.now)
			err := v.Apply(tt.id)
			if got := folderFiles(t, p.Dir()); !errors.Is(err, tt.wantErr) || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Apply(%d) 후 파일 = %v, error = %v; want %v, %v", tt.id, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestVariants_FS(t *testing.T) {
	tests := []struct {
		name    string
		id      int
		path    string
		want    string
		wantErr error
	}{
		{"안의 파일을 준다", 1, "a.html", "안 1", nil},
		{"안에 없는 파일은 디자인 폴더에서 준다", 1, "assets/logo.png", "logo", nil},
		{"없는 안은 없다고 알린다", 2, "a.html", "", history.ErrNoVariant},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, v, dirs := newVariants(t, 1)
			writeAll(t, dirs[0], files{"a.html": "안 1"})
			fsys, err := v.FS(tt.id)
			var got []byte
			if err == nil {
				got, err = fs.ReadFile(fsys, tt.path)
			}
			if string(got) != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("FS(%d) 의 %s = %q, %v; want %q, %v", tt.id, tt.path, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestVariants_Clear(t *testing.T) {
	tests := []struct {
		name     string
		prepared int
		want     map[string]files
	}{
		{"비교안을 치우면 복사본이 사라진다", 2, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, v, _ := newVariants(t, tt.prepared)
			must(t, v.Clear())
			if got := copies(t, p); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Clear() 후 복사본 = %v, want %v", got, tt.want)
			}
		})
	}
}
