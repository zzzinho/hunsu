package changes

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"

	"hunsu/internal/atomicfile"
	"hunsu/internal/workspace"
)

// record 는 바뀐 것 하나의 디스크 형식이다.
type record struct {
	Seq    int          `json:"seq"`
	Note   string       `json:"note"`
	By     By           `json:"by"`
	Undoes int          `json:"undoes"`
	Files  []fileRecord `json:"files"`
}

// fileRecord 의 Before 가 null 이면 파일이 없었고, After 가 비면 파일이 지워졌다. Before 는 UTF-8 이 아닌 파일도 그대로 담게 base64 로 쓴다.
type fileRecord struct {
	Path   string  `json:"path"`
	Before content `json:"before"`
	After  string  `json:"after"`
}

func (r record) change() Change {
	files := make([]string, len(r.Files))
	for i, f := range r.Files {
		files[i] = f.Path
	}
	return Change{Seq: r.Seq, Note: r.Note, By: r.By, Files: files, Undoes: r.Undoes}
}

const (
	folder = "changes"
	// 끝나지 않은 기록이다. 파일을 고치기 전에 쓰고, 다 고치면 이름을 <seq>.json 으로 바꾼다. 남아 있으면 고치다 멈춘 것이다.
	pendingName = "pending.json"
)

var recordName = regexp.MustCompile(`^[0-9]{6,}\.json$`)

// store 는 .hunsu/changes 의 기록 파일이다.
type store struct {
	root *os.Root
}

func openStore(ws *workspace.Workspace) (*store, error) {
	state, err := ws.StateDir()
	if err != nil {
		return nil, err
	}
	defer state.Close()
	if err := state.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	root, err := state.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	return &store{root: root}, nil
}

func (s *store) close() error { return s.root.Close() }

func fileName(seq int) string { return fmt.Sprintf("%06d.json", seq) }

func (s *store) begin(r record) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return atomicfile.Write(s.root, pendingName, data)
}

func (s *store) commit(seq int) error { return s.root.Rename(pendingName, fileName(seq)) }
func (s *store) abort() error         { return s.root.Remove(pendingName) }
func (s *store) remove(seq int) error { return s.root.Remove(fileName(seq)) }

// pending 은 끝나지 않은 기록이다. 없으면 ok 가 false 다.
func (s *store) pending() (r record, ok bool, err error) {
	r, err = s.read(pendingName)
	if errors.Is(err, fs.ErrNotExist) {
		return record{}, false, nil
	}
	return r, err == nil, err
}

func (s *store) load(seq int) (record, error) { return s.read(fileName(seq)) }

func (s *store) read(name string) (record, error) {
	data, err := s.root.ReadFile(name)
	if err != nil {
		return record{}, err
	}
	var r record
	if err := json.Unmarshal(data, &r); err != nil {
		return record{}, fmt.Errorf("change record %s: %w", name, err)
	}
	return r, nil
}

// all 은 끝난 기록 전부다. 오래된 것이 먼저다.
func (s *store) all() ([]Change, error) {
	entries, err := fs.ReadDir(s.root.FS(), ".")
	if err != nil {
		return nil, err
	}
	var changes []Change
	for _, e := range entries {
		if !recordName.MatchString(e.Name()) {
			continue
		}
		r, err := s.read(e.Name())
		if err != nil {
			return nil, err
		}
		changes = append(changes, r.change())
	}
	return changes, nil
}
