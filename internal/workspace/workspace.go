// Package workspace 는 v3 프로젝트 폴더의 파일을 종류와 이름으로 읽는다. 파일 안은 해석하지 않는다.
package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

type Kind int

const (
	Instructions Kind = iota + 1
	Tokens
	Component
	Frame
)

var (
	ErrInvalidName = errors.New("not a project file name")
	ErrNotFound    = errors.New("project file not found")
	ErrUnreadable  = errors.New("project file unreadable")
)

// 이름 없는 종류는 file 하나, 이름 있는 종류는 dir 안의 <이름>.html 이다.
type kindRule struct {
	kind Kind
	file string
	dir  string
	name *regexp.Regexp
}

var kinds = []kindRule{
	{kind: Instructions, file: "INSTRUCTIONS.md"},
	{kind: Tokens, file: "tokens.css"},
	{kind: Component, dir: "components", name: regexp.MustCompile(`^[a-z][a-z0-9-]*-[a-z0-9-]*$`)},
	{kind: Frame, dir: "frames", name: regexp.MustCompile(`^[a-z0-9-]+$`)},
}

const ext = ".html"

// File 은 검증된 프로젝트 파일 하나다. ParsePath 로만 만든다.
type File struct {
	kind Kind
	name string
}

func (f File) Kind() Kind   { return f.kind }
func (f File) Name() string { return f.name }

func (f File) Path() string {
	k := rule(f.kind)
	if k.file != "" {
		return k.file
	}
	return k.dir + "/" + f.name + ext
}

func rule(kind Kind) kindRule {
	i := slices.IndexFunc(kinds, func(k kindRule) bool { return k.kind == kind })
	return kinds[i]
}

// ParsePath 는 프로젝트 폴더 기준 경로를 파일로 바꾼다. 규칙에 맞지 않으면 ErrInvalidName 이다.
func ParsePath(p string) (File, error) {
	dir, base := path.Split(p)
	dir = strings.TrimSuffix(dir, "/")
	for _, k := range kinds {
		if k.file != "" && p == k.file {
			return File{kind: k.kind}, nil
		}
		if name, ok := strings.CutSuffix(base, ext); ok && k.dir != "" && dir == k.dir && k.name.MatchString(name) {
			return File{kind: k.kind, name: name}, nil
		}
	}
	return File{}, fmt.Errorf("%w: %q", ErrInvalidName, p)
}

// Index 는 폴더에 있는 프로젝트 파일 목록이다.
type Index struct {
	Instructions bool     `json:"instructions"`
	Tokens       bool     `json:"tokens"`
	Components   []string `json:"components"`
	Frames       []string `json:"frames"`
}

// Workspace 는 프로젝트 폴더 하나다. 폴더 밖과 폴더 밖을 가리키는 심볼릭 링크에는 닿지 않는다.
type Workspace struct {
	root *os.Root
}

// Open 은 있는 폴더만 연다. 없으면 만들지 않는다.
func Open(dir string) (*Workspace, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &Workspace{root: root}, nil
}

func (w *Workspace) Close() error { return w.root.Close() }

func (w *Workspace) Index() (Index, error) {
	components, err := w.names(Component)
	if err != nil {
		return Index{}, err
	}
	frames, err := w.names(Frame)
	if err != nil {
		return Index{}, err
	}
	return Index{Instructions: w.exists(Instructions), Tokens: w.exists(Tokens), Components: components, Frames: frames}, nil
}

func (w *Workspace) exists(kind Kind) bool {
	info, err := w.root.Lstat(File{kind: kind}.Path())
	return err == nil && info.Mode().IsRegular()
}

// names 는 kind 의 폴더에서 규칙에 맞는 일반 파일 이름들이다. ReadDir 은 이름 순이다.
func (w *Workspace) names(kind Kind) ([]string, error) {
	dir := rule(kind).dir
	entries, err := fs.ReadDir(w.root.FS(), dir)
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range entries {
		f, err := ParsePath(dir + "/" + e.Name())
		if err == nil && e.Type().IsRegular() {
			names = append(names, f.name)
		}
	}
	return names, nil
}

func (w *Workspace) Read(f File) ([]byte, error) {
	data, err := w.root.ReadFile(f.Path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, f.Path())
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	return data, nil
}
