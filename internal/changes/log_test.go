package changes_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"hunsu/internal/changes"
	"hunsu/internal/workspace"
)

const (
	tokens = "tokens.css"
	chip   = "components/reaction-chip.html"
	home   = "frames/home.html"
)

// files 는 경로마다 내용이다.
type files map[string]string

var project = files{tokens: "--a: 1; --b: 1;", chip: "칩"}

func with(changed files) files {
	all := maps.Clone(project)
	maps.Copy(all, changed)
	return all
}

func TestApply(t *testing.T) {
	stale := workspace.Rev([]byte("예전"))
	replace := func(path, old, new string) changes.Edit { return changes.Replace{File: file(path), Old: old, New: new} }
	put := func(path, content, rev string) changes.Edit {
		return changes.Put{File: file(path), Content: content, Rev: rev}
	}
	remove := func(path, rev string) changes.Edit { return changes.Delete{File: file(path), Rev: rev} }
	tests := []struct {
		name    string
		edits   []changes.Edit
		want    files
		wantIn  []string
		wantErr error
	}{
		{"한 번만 있는 글을 바꾼다", []changes.Edit{replace(chip, "칩", "큰 칩")}, with(files{chip: "큰 칩"}), []string{chip}, nil},
		{"같은 파일을 여러 번 고치면 순서대로 적용한다", []changes.Edit{replace(tokens, "--a: 1", "--c: 1"), replace(tokens, "--c: 1", "--c: 2")}, with(files{tokens: "--c: 2; --b: 1;"}), []string{tokens}, nil},
		{"rev 없이 새 파일을 만든다", []changes.Edit{put(home, "홈", "")}, with(files{home: "홈"}), []string{home}, nil},
		{"rev 가 맞으면 파일을 통째로 바꾼다", []changes.Edit{put(chip, "", workspace.Rev([]byte("칩")))}, with(files{chip: ""}), []string{chip}, nil},
		{"rev 가 맞으면 파일을 지운다", []changes.Edit{remove(chip, workspace.Rev([]byte("칩")))}, files{tokens: project[tokens]}, []string{chip}, nil},
		{"결과가 같은 파일은 기록에 넣지 않는다", []changes.Edit{replace(chip, "칩", "칩"), replace(tokens, "--a", "--c")}, with(files{tokens: "--c: 1; --b: 1;"}), []string{tokens}, nil},

		{"하나라도 맞지 않으면 앞의 것도 바꾸지 않는다", []changes.Edit{replace(chip, "칩", "큰 칩"), replace(tokens, "없는 글", "")}, project, nil, changes.ErrNoText},
		{"빈 글은 찾지 않는다", []changes.Edit{replace(tokens, "", "x")}, project, nil, changes.ErrNoText},
		{"두 번 있는 글은 바꾸지 않는다", []changes.Edit{replace(tokens, ": 1;", ": 2;")}, project, nil, changes.ErrManyTexts},
		{"없는 파일의 글은 바꾸지 못한다", []changes.Edit{replace(home, "홈", "")}, project, nil, workspace.ErrNotFound},
		{"있는 파일을 rev 없이 덮어쓰지 않는다", []changes.Edit{put(chip, "새 칩", "")}, project, nil, changes.ErrExists},
		{"그사이 바뀐 파일을 덮어쓰지 않는다", []changes.Edit{put(chip, "새 칩", stale)}, project, nil, changes.ErrStale},
		{"그사이 지워진 파일을 다시 만들지 않는다", []changes.Edit{put(home, "홈", stale)}, project, nil, workspace.ErrNotFound},
		{"그사이 바뀐 파일을 지우지 않는다", []changes.Edit{remove(chip, stale)}, project, nil, changes.ErrStale},
		{"없는 파일은 지우지 못한다", []changes.Edit{remove(home, stale)}, project, nil, workspace.ErrNotFound},
		{"아무것도 달라지지 않으면 거부한다", []changes.Edit{replace(chip, "칩", "칩")}, project, nil, changes.ErrNoChange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := folder(t, project)
			l, notified := open(t, dir)
			var want changes.Change
			var wantNotified []int
			if tt.wantErr == nil {
				want = changes.Change{Seq: 1, Note: "고친다", By: changes.Agent, Files: tt.wantIn}
				wantNotified = []int{1}
			}
			got, err := l.Apply(changes.Agent, "고친다", tt.edits)
			if !errors.Is(err, tt.wantErr) || !reflect.DeepEqual(got, want) {
				t.Errorf("Apply() = %+v, %v; want %+v, %v", got, err, want, tt.wantErr)
			}
			if now := contents(t, dir); !reflect.DeepEqual(now, tt.want) {
				t.Errorf("파일 = %q, want %q", now, tt.want)
			}
			if l.Seq() != want.Seq || !reflect.DeepEqual(*notified, wantNotified) {
				t.Errorf("Seq() = %d, 알림 %v; want %d, %v", l.Seq(), *notified, want.Seq, wantNotified)
			}
		})
	}
}

func TestApply_쓰기가_실패하면_모두_되돌린다(t *testing.T) {
	dir := folder(t, with(files{home: "홈"}))
	l, _ := open(t, dir)
	frames := filepath.Join(dir, "frames")
	if err := os.Chmod(frames, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(frames, 0o755) })
	_, err := l.Apply(changes.Agent, "고친다", []changes.Edit{
		changes.Replace{File: file(chip), Old: "칩", New: "큰 칩"},
		changes.Replace{File: file(home), Old: "홈", New: "새 홈"},
	})
	if now := contents(t, dir); !errors.Is(err, fs.ErrPermission) || !reflect.DeepEqual(now, with(files{home: "홈"})) || l.Seq() != 0 {
		t.Errorf("Apply() error = %v, 파일 %q, Seq() %d; want 권한 오류, 고치기 전의 파일, 0", err, now, l.Seq())
	}
}

// step 은 기록에 차례로 하는 일이다. undo 가 0 이 아니면 되돌리기, reopen 이면 다시 열기, outside 면 밖에서 고치기, 아니면 chip 을 그 내용으로 고치기다.
type step struct {
	set     string
	undo    int
	reopen  bool
	outside string
	wantErr error
}

func TestUndo(t *testing.T) {
	tests := []struct {
		name         string
		steps        []step
		want         string
		wantSeq      int
		wantUndoable int
	}{
		{"수정을 되돌리면 이전 내용이 되고 seq 는 커진다", []step{{set: "가"}, {undo: 1}}, "칩", 2, 0},
		{"되돌린 뒤에는 그 앞의 수정을 되돌린다", []step{{set: "가"}, {set: "나"}, {undo: 2}, {undo: 1}}, "칩", 4, 0},
		{"되돌린 뒤에 고치면 새 수정부터 되돌린다", []step{{set: "가"}, {set: "나"}, {undo: 2}, {set: "다"}, {undo: 4}}, "가", 5, 1},
		{"다시 열어도 seq 와 되돌리기가 이어진다", []step{{set: "가"}, {set: "나"}, {undo: 2}, {reopen: true}, {undo: 1}}, "칩", 4, 0},
		{"가장 최근의 수정이 아니면 되돌리지 않는다", []step{{set: "가"}, {set: "나"}, {undo: 1, wantErr: changes.ErrNotUndoable}}, "나", 2, 2},
		{"되돌리기는 되돌리지 않는다", []step{{set: "가"}, {undo: 1}, {undo: 2, wantErr: changes.ErrNotUndoable}}, "칩", 2, 0},
		{"수정한 뒤 밖에서 바뀐 파일은 되돌리지 않는다", []step{{set: "가"}, {outside: "밖"}, {undo: 1, wantErr: changes.ErrDiverged}}, "밖", 1, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := folder(t, project)
			l, _ := open(t, dir)
			for i, s := range tt.steps {
				var err error
				switch {
				case s.reopen:
					l, _ = open(t, dir)
				case s.outside != "":
					err = os.WriteFile(filepath.Join(dir, chip), []byte(s.outside), 0o644)
				case s.undo != 0:
					_, err = l.Undo(changes.User, s.undo)
				default:
					err = set(l, dir, s.set)
				}
				if !errors.Is(err, s.wantErr) {
					t.Fatalf("%d 번째 일의 error = %v, want %v", i+1, err, s.wantErr)
				}
			}
			_, undoable := l.Recent(0)
			if got := contents(t, dir)[chip]; got != tt.want || l.Seq() != tt.wantSeq || undoable != tt.wantUndoable {
				t.Errorf("내용 %q, Seq() %d, undoable %d; want %q, %d, %d", got, l.Seq(), undoable, tt.want, tt.wantSeq, tt.wantUndoable)
			}
		})
	}
}

func TestUndo_파일을_만들고_지운_것도_되돌린다(t *testing.T) {
	dir := folder(t, project)
	l, _ := open(t, dir)
	_, err := l.Apply(changes.Agent, "옮긴다", []changes.Edit{
		changes.Put{File: file(home), Content: "홈"},
		changes.Delete{File: file(chip), Rev: workspace.Rev([]byte("칩"))},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.Undo(changes.User, 1)
	want := changes.Change{Seq: 2, Note: "옮긴다", By: changes.User, Files: []string{home, chip}, Undoes: 1}
	if now := contents(t, dir); err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(now, project) {
		t.Errorf("Undo() = %+v, %v, 파일 %q; want %+v, 파일 %q", got, err, now, want, project)
	}
}

func TestRecent(t *testing.T) {
	const applied = 101
	dir := folder(t, project)
	l, _ := open(t, dir)
	for i := range applied {
		if err := set(l, dir, strings.Repeat("가", i+1)); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name     string
		n        int
		log      func() *changes.Log
		wantLen  int
		wantLast int
	}{
		{"최근 것부터 n 개만 준다", 30, func() *changes.Log { return l }, 30, 72},
		{"100개까지만 남긴다", 1000, func() *changes.Log { return l }, 100, 2},
		{"다시 열어도 남은 기록이 같다", 1000, func() *changes.Log { l, _ := open(t, dir); return l }, 100, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := tt.log().Recent(tt.n)
			if len(got) != tt.wantLen || got[0].Seq != applied || got[len(got)-1].Seq != tt.wantLast {
				t.Errorf("Recent(%d) = %d 개, %d … %d; want %d 개, %d … %d", tt.n, len(got), got[0].Seq, got[len(got)-1].Seq, tt.wantLen, applied, tt.wantLast)
			}
		})
	}
}

// 파일을 고치기 전에 쓴 기록(pending.json)은 다 고친 뒤 이름이 000001.json 으로 바뀐다. 이름을 되돌리면 고치다 죽은 것과 같다.
func TestOpen_고치다_멈춘_것은_그_전으로_돌린다(t *testing.T) {
	original := with(files{home: "홈"})
	changed := with(files{chip: "큰 칩", home: ""})
	delete(changed, home)
	tests := []struct {
		name    string
		stopped files
		want    files
	}{
		{"파일을 하나도 고치기 전에 멈췄다", original, original},
		{"파일 하나만 고치고 멈췄다", with(files{chip: "큰 칩", home: "홈"}), original},
		{"파일을 다 고치고 멈췄다", changed, original},
		{"멈춘 사이에 밖에서 고친 파일은 그대로 둔다", with(files{chip: "밖"}), with(files{chip: "밖", home: "홈"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := folder(t, original)
			l, _ := open(t, dir)
			if _, err := l.Apply(changes.Agent, "고친다", []changes.Edit{
				changes.Replace{File: file(chip), Old: "칩", New: "큰 칩"},
				changes.Delete{File: file(home), Rev: workspace.Rev([]byte("홈"))},
			}); err != nil {
				t.Fatal(err)
			}
			records := filepath.Join(dir, ".hunsu", "changes")
			if err := os.Rename(filepath.Join(records, "000001.json"), filepath.Join(records, "pending.json")); err != nil {
				t.Fatal(err)
			}
			write(t, dir, tt.stopped)

			reopened, _ := open(t, dir)
			if now := contents(t, dir); !reflect.DeepEqual(now, tt.want) || reopened.Seq() != 0 {
				t.Errorf("다시 연 뒤 파일 = %q, Seq() %d; want %q, 0", now, reopened.Seq(), tt.want)
			}
		})
	}
}

// 되돌리지 못하면 기록(pending.json)이 남아 다음 수정과 다음에 열 때 다시 되돌린다.
func TestLog_되돌리지_못한_것이_남으면(t *testing.T) {
	const locked, unlocked = 0o555, 0o755
	apply := func(l *changes.Log, _ string) error {
		_, err := l.Apply(changes.Agent, "고친다", []changes.Edit{changes.Replace{File: file(tokens), Old: "--a", New: "--c"}})
		return err
	}
	undo := func(l *changes.Log, _ string) error { _, err := l.Undo(changes.User, 1); return err }
	reopen := func(_ *changes.Log, dir string) error {
		ws, err := workspace.Open(dir)
		if err != nil {
			return err
		}
		defer ws.Close()
		l, err := changes.Open(ws, func(int) {})
		if err == nil {
			l.Close()
		}
		return err
	}
	stuck := with(files{chip: "큰 칩"})
	tests := []struct {
		name    string
		mode    os.FileMode
		do      func(l *changes.Log, dir string) error
		want    files
		wantErr error
	}{
		{"되돌릴 수 없는 동안은 고치지 않고 고친 채로 남은 파일을 알린다", locked, apply, stuck, changes.ErrUnsettled},
		{"되돌릴 수 없는 동안은 되돌리기도 하지 않는다", locked, undo, stuck, changes.ErrUnsettled},
		{"되돌릴 수 없는 동안은 열리지 않는다", locked, reopen, stuck, changes.ErrUnsettled},
		{"되돌릴 수 있게 되면 되돌린 뒤 고친다", unlocked, apply, with(files{tokens: "--c: 1; --b: 1;"}), nil},
		{"되돌릴 수 있게 되면 열 때 되돌린다", unlocked, reopen, project, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := folder(t, project)
			l, _ := open(t, dir)
			if err := set(l, dir, "큰 칩"); err != nil {
				t.Fatal(err)
			}
			records := filepath.Join(dir, ".hunsu", "changes")
			if err := os.Rename(filepath.Join(records, "000001.json"), filepath.Join(records, "pending.json")); err != nil {
				t.Fatal(err)
			}
			components := filepath.Join(dir, "components")
			t.Cleanup(func() { os.Chmod(components, unlocked) })
			if err := os.Chmod(components, tt.mode); err != nil {
				t.Fatal(err)
			}
			err := tt.do(l, dir)
			var unsettled *changes.UnsettledError
			if !errors.Is(err, tt.wantErr) || (errors.As(err, &unsettled) && !reflect.DeepEqual(unsettled.Files, []string{chip})) {
				t.Errorf("error = %v, want %v 와 고친 채로 남은 %s", err, tt.wantErr, chip)
			}
			if now := contents(t, dir); !reflect.DeepEqual(now, tt.want) {
				t.Errorf("파일 = %q, want %q", now, tt.want)
			}
		})
	}
}

func TestApply_동시에_온_수정은_하나씩_적용한다(t *testing.T) {
	const writers = 20
	dir := folder(t, project)
	l, notified := open(t, dir)
	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			if _, err := l.Apply(changes.Agent, "더한다", []changes.Edit{changes.Replace{File: file(tokens), Old: "--b", New: "+--b"}}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	want := "--a: 1; " + strings.Repeat("+", writers) + "--b: 1;"
	if got := contents(t, dir)[tokens]; got != want || l.Seq() != writers || len(*notified) != writers {
		t.Errorf("내용 %q, Seq() %d, 알림 %d 번; want %q, %d, %d", got, l.Seq(), len(*notified), want, writers, writers)
	}
}

func set(l *changes.Log, dir, content string) error {
	now, err := os.ReadFile(filepath.Join(dir, chip))
	if err != nil {
		return err
	}
	_, err = l.Apply(changes.Agent, content, []changes.Edit{changes.Put{File: file(chip), Content: content, Rev: workspace.Rev(now)}})
	return err
}

func file(path string) workspace.File {
	f, err := workspace.ParsePath(path)
	if err != nil {
		panic(err)
	}
	return f
}

func folder(t *testing.T, content files) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, content)
	return dir
}

func write(t *testing.T, dir string, content files) {
	t.Helper()
	for name, data := range content {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func open(t *testing.T, dir string) (*changes.Log, *[]int) {
	t.Helper()
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	notified := new([]int)
	l, err := changes.Open(ws, func(seq int) { *notified = append(*notified, seq) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l, notified
}

// contents 는 폴더에 있는 프로젝트 파일 전부다. 남은 임시 파일도 보인다. 기록(.hunsu)은 뺀다.
func contents(t *testing.T, dir string) files {
	t.Helper()
	all := files{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".hunsu" {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		name, _ := filepath.Rel(dir, path)
		all[name] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}
