package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"hunsu/internal/changes"
	"hunsu/internal/workspace"
)

var errEditShape = errors.New("give exactly one of: old and new, content (with rev if the file exists), or delete: true with rev")

// editArgs 의 포인터는 주지 않은 것과 빈 글을 가른다. new 가 빈 글이면 old 를 지우는 것이다.
type editArgs struct {
	Path    string  `json:"path"`
	Old     *string `json:"old"`
	New     *string `json:"new"`
	Content *string `json:"content"`
	Delete  bool    `json:"delete"`
	Rev     string  `json:"rev"`
}

func parseApply(args json.RawMessage) (note string, edits []changes.Edit, err error) {
	var in struct {
		Note  string     `json:"note"`
		Edits []editArgs `json:"edits"`
	}
	decoder := json.NewDecoder(bytes.NewReader(args))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		return "", nil, err
	}
	note = strings.TrimSpace(in.Note)
	if note == "" {
		return "", nil, errNote
	}
	if len(in.Edits) == 0 {
		return "", nil, errEdits
	}
	for i, e := range in.Edits {
		edit, err := e.parse()
		if err != nil {
			return "", nil, &changes.EditError{Number: i + 1, Path: e.Path, Err: err}
		}
		edits = append(edits, edit)
	}
	return note, edits, nil
}

func (e editArgs) parse() (changes.Edit, error) {
	f, err := workspace.ParsePath(e.Path)
	if err != nil {
		return nil, workspace.ErrInvalidName
	}
	replace, put := e.Old != nil && e.New != nil, e.Content != nil
	switch {
	case replace && !put && !e.Delete:
		return changes.Replace{File: f, Old: *e.Old, New: *e.New}, nil
	case put && e.Old == nil && e.New == nil && !e.Delete:
		return changes.Put{File: f, Content: *e.Content, Rev: e.Rev}, nil
	case e.Delete && e.Old == nil && e.New == nil && !put:
		return changes.Delete{File: f, Rev: e.Rev}, nil
	}
	return nil, errEditShape
}
