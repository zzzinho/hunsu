package screen

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"hunsu/internal/workspace"
)

var ErrInvalidAddress = errors.New("not an element address")

const (
	maxAddress = 512
	step       = `[A-Za-z0-9_-]{1,64}`
)

// 인스턴스가 먼저 나오고, 컴포넌트 안으로 한 번 들어가면 노드만 이어진다.
var steps = regexp.MustCompile(`^(?:` + step + `(?:/` + step + `)*(?:#` + step + `)*)?$`)

// Address 는 화면의 요소 하나다. 예: 02-extended:post/react-0#chip. Path 가 비면 프레임 자체다. ParseAddress 로만 만든다.
type Address struct {
	Frame workspace.File
	Path  string
}

func (a Address) String() string { return a.Frame.Name() + ":" + a.Path }

// Contains 는 path 의 요소가 a 이거나 a 아래에 있는지다.
func (a Address) Contains(path string) bool {
	rest, ok := strings.CutPrefix(path, a.Path)
	return ok && (a.Path == "" || rest == "" || rest[0] == '/' || rest[0] == '#')
}

func ParseAddress(s string) (Address, error) {
	name, path, ok := strings.Cut(s, ":")
	if !ok || len(s) > maxAddress || !steps.MatchString(path) {
		return Address{}, fmt.Errorf("%w: %.80q", ErrInvalidAddress, s)
	}
	frame, err := workspace.ParsePath("frames/" + name + ".html")
	if err != nil {
		return Address{}, fmt.Errorf("%w: %.80q", ErrInvalidAddress, s)
	}
	return Address{Frame: frame, Path: path}, nil
}
