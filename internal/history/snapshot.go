package history

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"

	"hunsu/internal/project"
)

// capture 는 지금 디자인 파일을 state 의 dir 에 복사하고, 내용을 나타내는 해시를 돌려준다.
// 실패하면 dir 을 지운다. 반쯤 쓴 복사본으로 되돌리면 빠진 파일이 지워진다.
func capture(p *project.Project, state *os.Root, dir string) (hash string, err error) {
	defer func() {
		if err != nil {
			err = errors.Join(err, state.RemoveAll(dir))
		}
	}()
	if err := state.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return digest(p, func(name string, data []byte) error {
		return state.WriteFile(path.Join(dir, name), data, 0o644)
	})
}

// digest 는 지금 디자인 파일의 내용을 나타내는 해시다. visit 이 있으면 읽은 파일마다 부른다.
func digest(p *project.Project, visit func(name string, data []byte) error) (string, error) {
	listing, err := p.List()
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	for _, name := range listing.Files() {
		data, err := p.Read(name)
		if err != nil {
			return "", err
		}
		if visit != nil {
			if err := visit(name, data); err != nil {
				return "", err
			}
		}
		fmt.Fprintf(sum, "%s\x00%d\x00", name, len(data))
		sum.Write(data)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// restore 는 dir 에 복사해 둔 파일로 디자인 파일을 되돌린다. 그 뒤에 생긴 파일은 지우고, 디자인 파일이 아닌 것은 무시한다.
func restore(p *project.Project, state *os.Root, dir string) error {
	saved, err := fs.Glob(state.FS(), path.Join(dir, "*"))
	if err != nil {
		return err
	}
	var savedNames []string
	for _, s := range saved {
		if name := path.Base(s); project.Editable(name) {
			savedNames = append(savedNames, name)
		}
	}
	listing, err := p.List()
	if err != nil {
		return err
	}
	for _, name := range listing.Files() {
		if !slices.Contains(savedNames, name) {
			if err := p.Remove(name); err != nil {
				return err
			}
		}
	}
	for _, name := range savedNames {
		data, err := state.ReadFile(path.Join(dir, name))
		if err != nil {
			return err
		}
		if err := p.Write(name, data); err != nil {
			return err
		}
	}
	return nil
}

// numbered 는 dir 아래 순번 이름(000001…)을 오래된 것부터 돌려준다. Finder 의 .DS_Store 같은 다른 이름은 뺀다.
func numbered(state *os.Root, dir string) ([]string, error) {
	entries, err := fs.ReadDir(state.FS(), dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var names []string
	for _, e := range entries {
		if _, convErr := strconv.Atoi(e.Name()); convErr == nil && e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, err
}

// 오래된 것을 지운 뒤에도 겹치지 않도록 마지막 순번 다음을 쓴다.
func next(names []string) string {
	last := 0
	if len(names) > 0 {
		last, _ = strconv.Atoi(names[len(names)-1])
	}
	return name(last + 1)
}

func name(id int) string { return fmt.Sprintf("%06d", id) }

func prune(state *os.Root, dir string, names []string, keep int) error {
	for len(names) > keep {
		if err := state.RemoveAll(path.Join(dir, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}
