// Package screen 은 열린 화면이 알려 준 것을 메모리에만 둔다: 가리킨 요소, 그린 결과, 열린 화면.
package screen

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
)

var (
	ErrNoScreen  = errors.New("no hunsu screen is open")
	ErrFutureSeq = errors.New("the report is for a seq that does not exist yet")
)

type Problem struct {
	File    string `json:"file"`
	Message string `json:"message"`
}

// Rect 는 프레임 왼쪽 위 기준의 x, y, 너비, 높이다. 단위는 CSS px 다.
type Rect [4]float64

// Node 는 그려진 요소 하나다. Hidden 이면 Rect 와 Style 이 없다.
type Node struct {
	Path      string            `json:"path"`
	Component string            `json:"component"`
	Rect      Rect              `json:"rect"`
	Text      string            `json:"text"`
	Style     map[string]string `json:"style"`
	Hidden    bool              `json:"hidden"`
}

type Frame struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Nodes  []Node  `json:"nodes"`
}

// Report 는 화면이 Seq 의 프로젝트를 그린 결과다. 화면이 보낼 때 Frames 에는 다시 그린 프레임만 있고, Screen 이 주는 것에는 전부 있다.
// 그리지 못한 프레임은 nil 이다. 앞에 그린 값은 지금 파일의 것이 아니므로 남기지 않는다.
type Report struct {
	Seq      int               `json:"seq"`
	Problems []Problem         `json:"problems"`
	Frames   map[string]*Frame `json:"frames"`
}

type Screen struct {
	mu          sync.Mutex
	seq         int
	selection   *Address
	report      *Report
	reported    chan struct{}
	connections map[*Connection]struct{}
}

// New 의 seq 는 0 이다. 그 뒤의 seq 는 Changed 로 받는다.
func New() *Screen {
	return &Screen{reported: make(chan struct{}), connections: map[*Connection]struct{}{}}
}

// State 는 열린 화면이 모두 함께 따르는 것이다. Selection 은 가리킨 요소의 주소이고, 없으면 비어 있다.
type State struct {
	Seq       int    `json:"seq"`
	Selection string `json:"selection"`
}

// Connection 은 열린 화면 하나다.
type Connection struct {
	changes chan State
	screen  *Screen
}

// Connect 는 화면이 열렸음을 알린다. 다 쓰면 Close 한다.
func (s *Screen) Connect() *Connection {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := &Connection{changes: make(chan State, 1), screen: s}
	c.changes <- s.state()
	s.connections[c] = struct{}{}
	return c
}

// Changes 는 지금 상태를 바로 주고, 바뀔 때마다 새 상태를 준다. 늦게 받으면 마지막 것만 남는다.
func (c *Connection) Changes() <-chan State { return c.changes }

func (c *Connection) Close() {
	c.screen.mu.Lock()
	defer c.screen.mu.Unlock()
	delete(c.screen.connections, c)
}

// IsOpen 은 지금 열린 화면이 있는지다.
func (s *Screen) IsOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.connections) > 0
}

func (s *Screen) state() State {
	if s.selection == nil {
		return State{Seq: s.seq}
	}
	return State{Seq: s.seq, Selection: s.selection.String()}
}

func (s *Screen) publish() {
	for c := range s.connections {
		select {
		case <-c.changes:
		default:
		}
		c.changes <- s.state()
	}
}

func (s *Screen) Changed(seq int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq = seq
	s.publish()
}

// Select 는 사용자가 가리킨 요소를 바꾼다. nil 이면 선택을 푼다.
func (s *Screen) Select(to *Address) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.selection = to
	s.publish()
}

// SelectFrom 은 지금 선택의 주소가 was 일 때만 바꾼다. 화면이 스스로 바꿀 때 다른 화면이 그사이 고른 것을 덮지 않는다.
func (s *Screen) SelectFrom(was string, to *Address) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state().Selection != was {
		return
	}
	s.selection = to
	s.publish()
}

// Selection 은 사용자가 가리킨 요소다. 없으면 ok 가 false 다.
func (s *Screen) Selection() (a Address, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.selection == nil {
		return Address{}, false
	}
	return *s.selection, true
}

// Report 는 화면이 그린 결과를 앞의 보고에 더한다. frames 는 지금 프로젝트에 있는 프레임이다.
// 화면이 여럿이면 늦은 화면의 보고가 앞선 화면의 것을 덮지 않게, 가진 것보다 오래된 보고는 버린다.
func (s *Screen) Report(r Report, frames []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Seq > s.seq || r.Seq < 0 {
		return ErrFutureSeq
	}
	merged := map[string]*Frame{}
	if s.report != nil {
		if r.Seq < s.report.Seq {
			return nil
		}
		maps.Copy(merged, s.report.Frames)
	}
	maps.Copy(merged, r.Frames)
	maps.DeleteFunc(merged, func(name string, _ *Frame) bool { return !slices.Contains(frames, name) })
	r.Frames = merged
	s.report = &r
	close(s.reported)
	s.reported = make(chan struct{})
	return nil
}

// Latest 는 마지막으로 그린 결과다. 아직 없으면 ok 가 false 다. 받은 쪽은 고치지 않는다.
func (s *Screen) Latest() (r Report, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.report == nil {
		return Report{}, false
	}
	return *s.report, true
}

// Wait 는 seq 나 그 뒤를 그린 보고를 ctx 가 끝날 때까지 기다린다. 열린 화면이 없으면 기다리지 않고 ErrNoScreen 이다.
func (s *Screen) Wait(ctx context.Context, seq int) (Report, error) {
	for {
		s.mu.Lock()
		report, reported, open := s.report, s.reported, len(s.connections) > 0
		s.mu.Unlock()
		if report != nil && report.Seq >= seq {
			return *report, nil
		}
		if !open {
			return Report{}, ErrNoScreen
		}
		select {
		case <-reported:
		case <-ctx.Done():
			return Report{}, ctx.Err()
		}
	}
}
