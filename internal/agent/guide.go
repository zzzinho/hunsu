package agent

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"hunsu/internal/workspace"
)

//go:embed format.md
var format string

// Instructions 는 연결할 때 주는 안내다. 자세한 것은 guide 가 준다.
const Instructions = "hunsu shows a design (frames built from components) on a screen the user is looking at. You read and change its files only with these tools. " +
	"Call guide first, once per session. When the user says \"this\" or points at something, call selection."

func (t tools) guide(context.Context, json.RawMessage) (string, error) {
	idx, err := t.ws.Index()
	if err != nil {
		return "", err
	}
	rules, err := t.projectRules()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("=== INSTRUCTIONS.md (rules of this project) ===\n%s\n\n%s\n=== Files ===\n%s\n",
		rules, strings.Replace(format, "{{base.css}}", strings.TrimSpace(t.baseCSS), 1), strings.Join(idx.Paths(), "\n")), nil
}

func (t tools) projectRules() (string, error) {
	f, err := workspace.ParsePath("INSTRUCTIONS.md")
	if err != nil {
		return "", err
	}
	data, err := t.ws.Read(f)
	if errors.Is(err, workspace.ErrNotFound) {
		return "(this project has none)", nil
	}
	return strings.TrimSpace(string(data)), err
}
