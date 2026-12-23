// Package changes 는 프로젝트가 바뀐 기록이다. 모든 수정은 여기를 거쳐 하나씩 적용되고, 되돌릴 수 있다.
package changes

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"

	"hunsu/internal/workspace"
)

var (
	ErrNotUndoable = errors.New("this is not the change that can be undone now")
	ErrDiverged    = errors.New("a file changed outside hunsu after this change, so it cannot be undone")
	ErrUnsettled   = errors.New("a change stopped halfway and hunsu could not roll it back")
)

// UnsettledError 는 고치다 멈춘 것을 되돌리지 못해 파일이 섞여 있다는 뜻이다. Files 는 되돌리지 못한 파일이고, 기록을 읽지 못해
// 모르면 비어 있다. 기록이 남아 있어 다음 수정과 다음에 열 때 다시 되돌린다. 그때까지 새로 고치지도 열리지도 않는다.
type UnsettledError struct {
	Files []string
	Err   error
}

func (e *UnsettledError) Error() string {
	state := "Its record is unreadable, so it is unknown which files it changed"
	if len(e.Files) > 0 {
		state = fmt.Sprintf("Not rolled back: %s. The other files are as before that change", strings.Join(e.Files, ", "))
	}
	return fmt.Sprintf("%v. %s. hunsu tries again on the next apply or undo, and when it starts; it does not start until this works. Tell the user. Cause: %v",
		ErrUnsettled, state, e.Err)
}

func (e *UnsettledError) Unwrap() []error { return []error{ErrUnsettled, e.Err} }

// By 는 고친 쪽이다.
type By string

const (
	Agent By = "agent"
	User  By = "user"
)

// Change 는 바뀐 것 하나다. Undoes 는 되돌리기일 때 되돌린 seq 이고, 아니면 0 이다.
type Change struct {
	Seq    int      `json:"seq"`
	Note   string   `json:"note"`
	By     By       `json:"by"`
	Files  []string `json:"files"`
	Undoes int      `json:"undoes"`
}

// keep 은 남기는 기록의 수다. 이보다 오래된 것은 되돌릴 수 없다.
const keep = 100

type Log struct {
	ws      *workspace.Workspace
	store   *store
	changed func(seq int)

	mu sync.Mutex
	// 오래된 것이 먼저다.
	changes []Change
}

// Open 은 폴더에 남은 기록을 이어 간다. 고치다 멈춘 것이 있으면 그 전으로 돌린다.
// changed 는 바뀔 때마다 새 seq 로 부른다. Log 의 다른 메서드를 부르면 안 된다.
func Open(ws *workspace.Workspace, changed func(seq int)) (*Log, error) {
	s, err := openStore(ws)
	if err != nil {
		return nil, err
	}
	l := &Log{ws: ws, store: s, changed: changed}
	if err := l.settle(); err != nil {
		return nil, errors.Join(err, s.close())
	}
	if l.changes, err = s.all(); err != nil {
		return nil, errors.Join(err, s.close())
	}
	l.prune()
	return l, nil
}

func (l *Log) Close() error { return l.store.close() }

// Seq 는 프로젝트가 바뀐 횟수다.
func (l *Log) Seq() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seq()
}

func (l *Log) seq() int {
	if len(l.changes) == 0 {
		return 0
	}
	return l.changes[len(l.changes)-1].Seq
}

// Recent 는 최근 n 개와 지금 되돌릴 수 있는 seq 다. 최근 것이 먼저고, 되돌릴 것이 없으면 0 이다.
func (l *Log) Recent(n int) (changes []Change, undoable int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	changes = append([]Change{}, l.changes[max(0, len(l.changes)-n):]...)
	slices.Reverse(changes)
	return changes, l.undoable()
}

// undoable 은 아직 되돌리지 않은 가장 최근의 수정이다. 되돌리기는 되돌리지 않는다.
func (l *Log) undoable() int {
	undone := map[int]bool{}
	for _, c := range slices.Backward(l.changes) {
		if c.Undoes == 0 && !undone[c.Seq] {
			return c.Seq
		}
		undone[c.Undoes] = true
	}
	return 0
}

// Apply 는 edits 를 바뀐 것 하나로 적용한다. 하나라도 맞지 않으면 아무것도 바꾸지 않고 *EditError 를 준다.
func (l *Log) Apply(by By, note string, edits []Edit) (Change, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.settle(); err != nil {
		return Change{}, err
	}
	revisions, err := plan(edits, l.read)
	if err != nil {
		return Change{}, err
	}
	return l.write(record{Note: note, By: by}, revisions)
}

// Undo 는 seq 가 지금 되돌릴 수 있는 것일 때만 되돌린다. 되돌린 것도 바뀐 것이다.
func (l *Log) Undo(by By, seq int) (Change, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.settle(); err != nil {
		return Change{}, err
	}
	if seq == 0 || seq != l.undoable() {
		return Change{}, ErrNotUndoable
	}
	target, err := l.store.load(seq)
	if err != nil {
		return Change{}, err
	}
	var revisions []revision
	for _, r := range target.Files {
		f, err := workspace.ParsePath(r.Path)
		if err != nil {
			return Change{}, err
		}
		now, err := l.read(f)
		if err != nil {
			return Change{}, err
		}
		if now.rev() != r.After {
			return Change{}, fmt.Errorf("%w: %s", ErrDiverged, r.Path)
		}
		revisions = append(revisions, revision{file: f, before: now, after: r.Before})
	}
	return l.write(record{Note: target.Note, By: by, Undoes: seq}, revisions)
}

// write 는 기록을 먼저 남기고 파일을 고친다. 도중에 실패하면 고친 파일을 되돌린다.
func (l *Log) write(r record, revisions []revision) (Change, error) {
	r.Seq = l.seq() + 1
	for _, v := range revisions {
		r.Files = append(r.Files, fileRecord{Path: v.file.Path(), Before: v.before, After: v.after.rev()})
	}
	if err := l.store.begin(r); err != nil {
		return Change{}, err
	}
	if err := l.writeFiles(revisions); err != nil {
		return Change{}, errors.Join(l.settle(), err)
	}
	if err := l.store.commit(r.Seq); err != nil {
		return Change{}, errors.Join(l.settle(), err)
	}
	c := r.change()
	l.changes = append(l.changes, c)
	l.prune()
	l.changed(c.Seq)
	return c, nil
}

func (l *Log) writeFiles(revisions []revision) error {
	for _, v := range revisions {
		if err := l.put(v.file, v.after); err != nil {
			return err
		}
	}
	return nil
}

// settle 은 끝나지 않은 기록이 있으면 파일을 그 전으로 돌리고 기록을 지운다. 몇 번을 해도 결과가 같다.
// 되돌리지 못한 파일이 있으면 나머지를 되돌리고 기록을 남긴 채 *UnsettledError 를 준다.
func (l *Log) settle() error {
	r, ok, err := l.store.pending()
	if err != nil {
		return &UnsettledError{Err: err}
	}
	if !ok {
		return nil
	}
	var left []string
	var causes []error
	for _, fr := range r.Files {
		if err := l.rollBack(fr); err != nil {
			left, causes = append(left, fr.Path), append(causes, err)
		}
	}
	if len(left) > 0 {
		return &UnsettledError{Files: left, Err: errors.Join(causes...)}
	}
	return l.store.abort()
}

// 기록의 결과와 다른 파일은 멈춘 사이에 밖에서 고친 것이라 그대로 둔다.
func (l *Log) rollBack(fr fileRecord) error {
	f, err := workspace.ParsePath(fr.Path)
	if err != nil {
		return err
	}
	now, err := l.read(f)
	if err != nil || now.rev() != fr.After {
		return err
	}
	return l.put(f, fr.Before)
}

func (l *Log) read(f workspace.File) (content, error) {
	data, err := l.ws.Read(f)
	if errors.Is(err, workspace.ErrNotFound) {
		return nil, nil
	}
	return data, err
}

func (l *Log) put(f workspace.File, c content) error {
	if c == nil {
		return l.ws.Remove(f)
	}
	return l.ws.Write(f, c)
}

// 지우지 못한 기록은 다음에 열 때 다시 지운다.
func (l *Log) prune() {
	for len(l.changes) > keep {
		if err := l.store.remove(l.changes[0].Seq); err != nil {
			log.Printf("changes: %v", err)
		}
		l.changes = l.changes[1:]
	}
}
