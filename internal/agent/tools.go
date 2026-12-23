// Package agent 는 에이전트가 프로젝트를 읽고 고치는 MCP 도구다.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"hunsu/internal/changes"
	"hunsu/internal/mcp"
	"hunsu/internal/screen"
	"hunsu/internal/workspace"
)

const (
	maxPaths = 20
	// 화면이 고친 것을 다시 그리고 알리기를 기다리는 시간이다.
	renderWait = 5 * time.Second
)

var (
	errPaths = fmt.Errorf("give 1 to %d paths", maxPaths)
	errNote  = errors.New("give a note: one short sentence about what changes, for the user")
	errEdits = errors.New("give at least one edit")
	errUndo  = errors.New("there is no change to undo")
)

type tools struct {
	ws      *workspace.Workspace
	log     *changes.Log
	screen  *screen.Screen
	baseCSS string
}

// Tools 의 baseCSS 는 렌더러가 프레임마다 넣는 CSS 다.
func Tools(ws *workspace.Workspace, log *changes.Log, s *screen.Screen, baseCSS string) []mcp.Tool {
	t := tools{ws: ws, log: log, screen: s, baseCSS: baseCSS}
	return []mcp.Tool{
		tool("guide", "The project's rules, the file format and the list of files. Call it once per session, before anything else.", noArgs, t.guide),
		tool("selection", "The element the user clicked on the hunsu screen: its address, component, source files, the frames that use the component, and its measured size and style. "+
			"Call it when the user says \"this\" or \"here\", or asks for a change without naming the element.", noArgs, t.selection),
		tool("read", "Reads project files with their rev. Read only the files you need.", readArgs, t.read),
		tool("inspect", "Measured position, size, text and computed style of an element and what is under it, as drawn on the user's screen. "+
			"Use it instead of working values out from CSS. A frame address such as \"home:\" gives the whole frame.", inspectArgs, t.inspect),
		tool("apply", "Changes project files. One call is one change the user can undo, so put everything for one request in one call. "+
			"If any edit does not fit, nothing changes. Answers with the problems found after the screen draws the result.", applyArgs, t.apply),
		tool("undo", "Undoes the most recent change that is not undone yet, whether you or the user made the request. Undo itself cannot be undone.", noArgs, t.undo),
	}
}

func object(properties map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func property(kind, description string) map[string]any {
	return map[string]any{"type": kind, "description": description}
}

var (
	noArgs   = object(map[string]any{})
	readArgs = object(map[string]any{
		"paths": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": maxPaths,
			"description": "Such as components/post-card.html or tokens.css"},
	}, "paths")
	inspectArgs = object(map[string]any{"address": property("string", "Such as home:post/react-0#chip, or home: for the whole frame")}, "address")
	applyArgs   = object(map[string]any{
		"note": property("string", "One short sentence for the user about what changes, in the user's language"),
		"edits": map[string]any{
			"type": "array", "minItems": 1,
			"description": "Applied in order. Each edit is one of: {path, old, new} replaces text that is in the file exactly once; " +
				"{path, content, rev} writes the whole file, without rev for a new file; {path, delete: true, rev} deletes the file.",
			"items": object(map[string]any{
				"path":    property("string", "Project file path"),
				"old":     property("string", "Text to replace, exactly as in the file. It must be there exactly once"),
				"new":     property("string", "Text to put in its place"),
				"content": property("string", "The whole new content of the file"),
				"delete":  property("boolean", "true deletes the file"),
				"rev":     property("string", "The file's rev from read or apply"),
			}, "path"),
		},
	}, "note", "edits")
)

func tool(name, description string, schema map[string]any, call func(context.Context, json.RawMessage) (string, error)) mcp.Tool {
	return mcp.Tool{Name: name, Description: description, InputSchema: schema, Call: func(ctx context.Context, args json.RawMessage) (mcp.Result, error) {
		text, err := call(ctx, args)
		return mcp.Result{Text: text}, err
	}}
}

func (t tools) read(_ context.Context, args json.RawMessage) (string, error) {
	var in struct {
		Paths []string `json:"paths"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return "", err
	}
	if len(in.Paths) == 0 || len(in.Paths) > maxPaths {
		return "", errPaths
	}
	var out strings.Builder
	for _, path := range in.Paths {
		data, err := t.readFile(path)
		if err != nil {
			fmt.Fprintf(&out, "=== %s: %v ===\n", path, err)
			continue
		}
		fmt.Fprintf(&out, "=== %s (rev %s) ===\n%s\n", path, workspace.Rev(data), strings.TrimSuffix(string(data), "\n"))
	}
	return out.String(), nil
}

func (t tools) readFile(path string) ([]byte, error) {
	f, err := workspace.ParsePath(path)
	if err != nil {
		return nil, workspace.ErrInvalidName
	}
	data, err := t.ws.Read(f)
	if errors.Is(err, workspace.ErrNotFound) {
		return nil, workspace.ErrNotFound
	}
	return data, err
}

func (t tools) apply(ctx context.Context, args json.RawMessage) (string, error) {
	note, edits, err := parseApply(args)
	if err != nil {
		return "", unchanged(err)
	}
	change, err := t.log.Apply(changes.Agent, note, edits)
	if err != nil {
		return "", unchanged(err)
	}
	return fmt.Sprintf("Applied as seq %d.\n%s%s", change.Seq, t.revs(change.Files), t.rendered(ctx, change.Seq)), nil
}

func (t tools) undo(ctx context.Context, _ json.RawMessage) (string, error) {
	_, undoable := t.log.Recent(0)
	// 되돌릴 것이 없어도 부른다. 멈춘 수정이 남았으면 되돌린다.
	change, err := t.log.Undo(changes.Agent, undoable)
	if undoable == 0 && errors.Is(err, changes.ErrNotUndoable) {
		return "", errUndo
	}
	if err != nil {
		return "", unchanged(err)
	}
	return fmt.Sprintf("Undid seq %d: %s\nThe project is now at seq %d.\n%s%s", change.Undoes, change.Note, change.Seq, t.revs(change.Files), t.rendered(ctx, change.Seq)), nil
}

// unchanged 는 고치지 못한 까닭이다. 되돌리지 못한 파일이 남았으면 바뀐 것이 없다고 하지 않는다.
func unchanged(err error) error {
	if errors.Is(err, changes.ErrUnsettled) {
		return err
	}
	return fmt.Errorf("nothing changed. %w", err)
}

func (t tools) revs(files []string) string {
	var out strings.Builder
	for _, path := range files {
		data, err := t.readFile(path)
		switch {
		case errors.Is(err, workspace.ErrNotFound):
			fmt.Fprintf(&out, "%s deleted\n", path)
		case err != nil:
			fmt.Fprintf(&out, "%s: %v\n", path, err)
		default:
			fmt.Fprintf(&out, "%s rev %s\n", path, workspace.Rev(data))
		}
	}
	return out.String()
}

// rendered 는 화면이 seq 를 그린 뒤의 문제다. 확인하지 못했으면 그렇게 말한다.
func (t tools) rendered(ctx context.Context, seq int) string {
	ctx, cancel := context.WithTimeout(ctx, renderWait)
	defer cancel()
	report, err := t.screen.Wait(ctx, seq)
	switch {
	case errors.Is(err, screen.ErrNoScreen):
		return "Not checked: no hunsu screen is open."
	case err != nil:
		return fmt.Sprintf("Not checked: the open hunsu screen did not report within %v.", renderWait)
	case len(report.Problems) == 0:
		return "Rendered. No problems."
	}
	return "Rendered with problems. The change stays applied." + problemList(report.Problems)
}

// problemList 는 문제를 한 줄에 하나씩 적는다. files 를 주면 그 파일의 것만이다.
func problemList(problems []screen.Problem, files ...string) string {
	var out strings.Builder
	for _, p := range problems {
		if len(files) == 0 || slices.Contains(files, p.File) {
			fmt.Fprintf(&out, "\n- %s: %s", p.File, p.Message)
		}
	}
	return out.String()
}
