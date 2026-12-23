package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"hunsu/internal/screen"
	"hunsu/internal/workspace"
)

var (
	errNoSelection = errors.New("nothing is selected. Ask the user to click the element on the hunsu screen")
	errNoFrame     = errors.New("there is no such frame in the project")
	errNotMeasured = errors.New("this frame is not measured yet. Ask the user to open or reload the hunsu screen")
	errNotDrawn    = errors.New("this frame could not be drawn")
	errNoElement   = errors.New("no element with this address was drawn. Inspect the frame to see the addresses")
)

// measuredAt 은 잰 값의 자리가 무엇을 기준으로 하는지다. 화면은 스크롤을 되돌리기 전에 잰다.
const measuredAt = "CSS px, from the frame's top left before any scrolling"

func (t tools) inspect(_ context.Context, args json.RawMessage) (string, error) {
	var in struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return "", err
	}
	address, err := screen.ParseAddress(in.Address)
	if err != nil {
		return "", err
	}
	if err := t.checkFrame(address); err != nil {
		return "", err
	}
	report, _ := t.screen.Latest()
	frame, ok := report.Frames[address.Frame.Name()]
	if !ok {
		return "", errNotMeasured
	}
	if frame == nil {
		return "", fmt.Errorf("%s%w. Fix its problems:%s", t.staleness(report), errNotDrawn, problemList(report.Problems, address.Frame.Path()))
	}
	under := slices.DeleteFunc(slices.Clone(frame.Nodes), func(n screen.Node) bool { return !address.Contains(n.Path) })
	if len(under) == 0 && address.Path != "" {
		return "", fmt.Errorf("%s%w", t.staleness(report), errNoElement)
	}
	var out strings.Builder
	out.WriteString(t.staleness(report))
	fmt.Fprintf(&out, "frame %s %s×%s. Each line: path  x,y width×height  <component>  \"text\"  style (%s)\n",
		address.Frame.Name(), number(frame.Width), number(frame.Height), measuredAt)
	for _, n := range under {
		out.WriteString(line(n) + "\n")
	}
	return out.String(), nil
}

func (t tools) selection(context.Context, json.RawMessage) (string, error) {
	address, ok := t.screen.Selection()
	if !ok {
		return "", errNoSelection
	}
	if err := t.checkFrame(address); err != nil {
		return "", fmt.Errorf("%s: %w. Ask the user to click again", address, err)
	}
	report, _ := t.screen.Latest()
	frame, reported := report.Frames[address.Frame.Name()]
	var out strings.Builder
	fmt.Fprintf(&out, "address: %s\n", address)
	if !t.screen.IsOpen() {
		out.WriteString("no hunsu screen is open now. The user selected this earlier\n")
	}
	if frame == nil {
		reason := errNotDrawn
		if !reported {
			reason = errNotMeasured
		}
		fmt.Fprintf(&out, "component: unknown\nfiles:\n- %s\n%smeasured: unknown, %v\n", address.Frame.Path(), selectionProblems(report, address.Frame.Path()), reason)
		return out.String(), nil
	}
	chain := componentsAround(address.Path, frame.Nodes)
	fmt.Fprintf(&out, "components, outer to inner: %s\nfiles:\n", describe(chain))
	named := []string{address.Frame.Path()}
	for i, n := range slices.Backward(chain) {
		role := "contains it"
		if i == len(chain)-1 && draws(n, address.Path) {
			role = "draws this element"
		}
		path := fmt.Sprintf("components/%s.html", n.Component)
		named = append(named, path)
		fmt.Fprintf(&out, "- %s (%s)\n", path, role)
	}
	fmt.Fprintf(&out, "- %s (places the instances and sets their attributes)\n%s", address.Frame.Path(), selectionProblems(report, named...))
	if len(chain) > 0 {
		usage, err := t.usage(chain[len(chain)-1].Component, report)
		if err != nil {
			return "", err
		}
		out.WriteString(usage)
	}
	fmt.Fprintf(&out, "measured (path  x,y width×height  <component>  \"text\"  style; %s):\n%s", measuredAt, t.staleness(report))
	at := slices.IndexFunc(frame.Nodes, func(n screen.Node) bool { return n.Path == address.Path })
	switch {
	case address.Path == "":
		fmt.Fprintf(&out, "the whole frame, %s×%s\n", number(frame.Width), number(frame.Height))
	case at < 0:
		out.WriteString("this element is not in the last drawing. It may be gone\n")
	default:
		out.WriteString(line(frame.Nodes[at]) + "\n")
	}
	return out.String(), nil
}

// selectionProblems 는 files 의 문제다. 겹친 이름처럼 주소가 사용자가 가리킨 것과 다른 요소를 가리키게 하는 문제가 있다.
func selectionProblems(r screen.Report, files ...string) string {
	list := problemList(r.Problems, files...)
	if list == "" {
		return ""
	}
	return "problems in these files:" + list + "\n"
}

func (t tools) checkFrame(a screen.Address) error {
	_, err := t.ws.Read(a.Frame)
	if errors.Is(err, workspace.ErrNotFound) {
		return errNoFrame
	}
	return err
}

func (t tools) staleness(r screen.Report) string {
	if now := t.log.Seq(); r.Seq != now {
		return fmt.Sprintf("Old values: measured at seq %d, but the project is at seq %d.\n", r.Seq, now)
	}
	return ""
}

// componentsAround 는 path 의 요소를 담은 컴포넌트다. 바깥 것이 먼저고, 요소 자신이 컴포넌트면 마지막이다.
func componentsAround(path string, nodes []screen.Node) []screen.Node {
	return slices.DeleteFunc(slices.Clone(nodes), func(n screen.Node) bool {
		return n.Component == "" || !(screen.Address{Path: n.Path}).Contains(path)
	})
}

// draws 는 n 의 컴포넌트가 path 의 요소를 그리는지다. n 의 slot 에 끼운 요소는 프레임이 그린다.
func draws(n screen.Node, path string) bool {
	return !strings.HasPrefix(path, n.Path+"/")
}

func describe(chain []screen.Node) string {
	if len(chain) == 0 {
		return "none"
	}
	names := make([]string, len(chain))
	for i, n := range chain {
		names[i] = fmt.Sprintf("%s (%s)", n.Component, n.Path)
	}
	return strings.Join(names, " > ")
}

// usage 는 component 가 그려진 프레임이다. 그리지 못한 프레임과 아직 재지 않은 프레임은 따로 알린다.
func (t tools) usage(component string, r screen.Report) (string, error) {
	idx, err := t.ws.Index()
	if err != nil {
		return "", err
	}
	var using, failed, unknown []string
	for _, name := range idx.Frames {
		frame, ok := r.Frames[name]
		switch {
		case !ok:
			unknown = append(unknown, name)
		case frame == nil:
			failed = append(failed, name)
		case slices.ContainsFunc(frame.Nodes, func(n screen.Node) bool { return n.Component == component }):
			using = append(using, name)
		}
	}
	text := fmt.Sprintf("frames using %s: %s\n", component, strings.Join(using, ", "))
	if len(failed) > 0 {
		text += fmt.Sprintf("frames that could not be drawn: %s\n", strings.Join(failed, ", "))
	}
	if len(unknown) > 0 {
		text += fmt.Sprintf("frames not measured yet: %s\n", strings.Join(unknown, ", "))
	}
	return text, nil
}

func line(n screen.Node) string {
	parts := []string{n.Path}
	if n.Hidden {
		parts = append(parts, "hidden")
	} else {
		parts = append(parts, fmt.Sprintf("%s,%s %s×%s", number(n.Rect[0]), number(n.Rect[1]), number(n.Rect[2]), number(n.Rect[3])))
	}
	if n.Component != "" {
		parts = append(parts, "<"+n.Component+">")
	}
	if n.Text != "" {
		parts = append(parts, strconv.Quote(n.Text))
	}
	if len(n.Style) > 0 {
		var style []string
		for _, name := range slices.Sorted(maps.Keys(n.Style)) {
			style = append(style, name+":"+compact(n.Style[name]))
		}
		parts = append(parts, strings.Join(style, "; "))
	}
	return strings.Join(parts, "  ")
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

var opaque = regexp.MustCompile(`rgb\((\d{1,3}), (\d{1,3}), (\d{1,3})\)`)

// compact 는 계산된 색 rgb(79, 70, 229) 를 #4f46e5 로 줄인다. 뜻은 그대로다.
func compact(value string) string {
	return opaque.ReplaceAllStringFunc(value, func(rgb string) string {
		hex := "#"
		for _, channel := range opaque.FindStringSubmatch(rgb)[1:] {
			n, _ := strconv.Atoi(channel)
			hex += fmt.Sprintf("%02x", n)
		}
		return hex
	})
}
