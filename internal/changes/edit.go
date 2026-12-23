package changes

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"hunsu/internal/workspace"
)

var (
	ErrNoText    = errors.New("the old text is not in the file. Read the file again and copy the text exactly")
	ErrManyTexts = errors.New("the old text is in the file more than once. Include more of the surrounding text")
	ErrStale     = errors.New("the rev is not the file's current rev. Read the file again")
	ErrExists    = errors.New("the file already exists. Read it and give its rev to replace it")
	ErrNoChange  = errors.New("the edits change nothing")
)

// content 는 파일 하나의 내용이다. nil 이면 파일이 없다. 빈 파일은 nil 이 아니다.
type content []byte

func (c content) rev() string {
	if c == nil {
		return ""
	}
	return workspace.Rev(c)
}

// Edit 은 파일 하나를 고치는 방법이다.
type Edit interface {
	file() workspace.File
	apply(now content) (content, error)
}

// Replace 는 파일에 한 번만 있는 글 Old 를 New 로 바꾼다.
type Replace struct {
	File     workspace.File
	Old, New string
}

// Put 은 파일 전체를 Content 로 바꾼다. 새 파일이면 Rev 가 비어 있다.
type Put struct {
	File    workspace.File
	Content string
	Rev     string
}

// Delete 는 파일을 지운다.
type Delete struct {
	File workspace.File
	Rev  string
}

func (e Replace) file() workspace.File { return e.File }
func (e Put) file() workspace.File     { return e.File }
func (e Delete) file() workspace.File  { return e.File }

func (e Replace) apply(now content) (content, error) {
	if now == nil {
		return nil, workspace.ErrNotFound
	}
	before, after, found := strings.Cut(string(now), e.Old)
	if e.Old == "" || !found {
		return nil, ErrNoText
	}
	// Old 가 자기와 겹쳐 나와도("aa" 와 "aaa") 두 번이다.
	if strings.Contains(string(now)[len(before)+1:], e.Old) {
		return nil, ErrManyTexts
	}
	return content(before + e.New + after), nil
}

func (e Put) apply(now content) (content, error) {
	switch {
	case now != nil && e.Rev == "":
		return nil, ErrExists
	case now == nil && e.Rev != "":
		return nil, workspace.ErrNotFound
	case now.rev() != e.Rev:
		return nil, ErrStale
	}
	return content(e.Content), nil
}

func (e Delete) apply(now content) (content, error) {
	switch {
	case now == nil:
		return nil, workspace.ErrNotFound
	case now.rev() != e.Rev:
		return nil, ErrStale
	}
	return nil, nil
}

// EditError 는 몇 번째 항목이 왜 안 되는지다. Number 는 1 부터 센다.
type EditError struct {
	Number int
	Path   string
	Err    error
}

func (e *EditError) Error() string { return fmt.Sprintf("edit %d (%s): %v", e.Number, e.Path, e.Err) }
func (e *EditError) Unwrap() error { return e.Err }

// revision 은 파일 하나가 바뀌기 전과 뒤다.
type revision struct {
	file          workspace.File
	before, after content
}

// plan 은 edits 를 순서대로 적용한 결과를 파일마다 하나로 모은다. 결과가 같은 파일은 뺀다. 파일을 쓰지 않는다.
func plan(edits []Edit, read func(workspace.File) (content, error)) ([]revision, error) {
	var revisions []revision
	for i, e := range edits {
		f := e.file()
		at := slices.IndexFunc(revisions, func(r revision) bool { return r.file == f })
		if at < 0 {
			now, err := read(f)
			if err != nil {
				return nil, &EditError{i + 1, f.Path(), err}
			}
			at = len(revisions)
			revisions = append(revisions, revision{file: f, before: now, after: now})
		}
		after, err := e.apply(revisions[at].after)
		if err != nil {
			return nil, &EditError{i + 1, f.Path(), err}
		}
		revisions[at].after = after
	}
	revisions = slices.DeleteFunc(revisions, func(r revision) bool { return r.before.rev() == r.after.rev() })
	if len(revisions) == 0 {
		return nil, ErrNoChange
	}
	return revisions, nil
}
