package screen_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"hunsu/internal/screen"
)

func TestReport(t *testing.T) {
	frame := func(width float64) *screen.Frame { return &screen.Frame{Width: width} }
	problem := []screen.Problem{{File: "frames/home.html", Message: "문제"}}
	tests := []struct {
		name    string
		reports []screen.Report
		frames  []string
		want    screen.Report
		wantErr error
	}{
		{"보고에 없는 프레임은 앞의 보고에서 이어 쓴다",
			[]screen.Report{{Seq: 1, Frames: map[string]*screen.Frame{"home": frame(1), "feed": frame(1)}}, {Seq: 2, Frames: map[string]*screen.Frame{"home": frame(2)}}},
			[]string{"home", "feed"}, screen.Report{Seq: 2, Frames: map[string]*screen.Frame{"home": frame(2), "feed": frame(1)}}, nil},
		{"그리지 못한 프레임(null)은 앞의 값을 버리고 그리지 못했다는 것만 남긴다",
			[]screen.Report{{Seq: 1, Frames: map[string]*screen.Frame{"home": frame(1)}}, {Seq: 2, Frames: map[string]*screen.Frame{"home": nil}}, {Seq: 2}},
			[]string{"home"}, screen.Report{Seq: 2, Frames: map[string]*screen.Frame{"home": nil}}, nil},
		{"문제는 마지막 보고의 것만 남는다",
			[]screen.Report{{Seq: 1, Problems: problem}, {Seq: 2}},
			nil, screen.Report{Seq: 2, Frames: map[string]*screen.Frame{}}, nil},
		{"프로젝트에서 없어진 프레임은 버린다",
			[]screen.Report{{Seq: 1, Frames: map[string]*screen.Frame{"home": frame(1), "feed": frame(1)}}, {Seq: 2}},
			[]string{"home"}, screen.Report{Seq: 2, Frames: map[string]*screen.Frame{"home": frame(1)}}, nil},
		{"지금보다 오래된 seq 의 보고도 받아 둔다",
			[]screen.Report{{Seq: 1, Problems: problem}},
			nil, screen.Report{Seq: 1, Problems: problem, Frames: map[string]*screen.Frame{}}, nil},
		{"늦은 화면의 보고는 앞선 화면의 보고를 덮지 않는다",
			[]screen.Report{{Seq: 2}, {Seq: 1, Problems: problem}},
			nil, screen.Report{Seq: 2, Frames: map[string]*screen.Frame{}}, nil},
		{"아직 없는 seq 의 보고는 거부한다", []screen.Report{{Seq: 3}}, nil, screen.Report{}, screen.ErrFutureSeq},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := screen.New()
			s.Changed(2)
			var err error
			for _, r := range tt.reports {
				err = s.Report(r, tt.frames)
			}
			got, _ := s.Latest()
			if !errors.Is(err, tt.wantErr) || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Report() error = %v, Latest() = %+v; want %v, %+v", err, got, tt.wantErr, tt.want)
			}
		})
	}
}

func TestWait(t *testing.T) {
	tests := []struct {
		name     string
		open     bool
		reported []int
		wantSeq  int
		wantTook time.Duration
		wantErr  error
	}{
		{"기다리는 seq 의 보고가 오면 바로 준다", true, []int{2}, 2, 1 * time.Second, nil},
		{"앞선 seq 의 보고는 넘기고 기다린다", true, []int{1, 2}, 2, 2 * time.Second, nil},
		{"더 뒤를 그린 보고도 그 수정을 담고 있어 준다", true, []int{3}, 3, 1 * time.Second, nil},
		{"보고가 오지 않으면 ctx 가 끝날 때 그만둔다", true, nil, 0, 5 * time.Second, context.DeadlineExceeded},
		{"열린 화면이 없으면 기다리지 않는다", false, nil, 0, 0, screen.ErrNoScreen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := screen.New()
				s.Changed(3)
				if tt.open {
					defer s.Connect().Close()
				}
				go func() {
					for _, seq := range tt.reported {
						time.Sleep(time.Second)
						s.Report(screen.Report{Seq: seq}, nil)
					}
				}()
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				start := time.Now()
				got, err := s.Wait(ctx, 2)
				if took := time.Since(start); got.Seq != tt.wantSeq || !errors.Is(err, tt.wantErr) || took != tt.wantTook {
					t.Errorf("Wait(2) = seq %d, %v, %v 뒤; want seq %d, %v, %v 뒤", got.Seq, err, took, tt.wantSeq, tt.wantErr, tt.wantTook)
				}
			})
		})
	}
}

func TestConnection(t *testing.T) {
	pick := func(address string) func(*screen.Screen) {
		return func(s *screen.Screen) { s.Select(parse(t, address)) }
	}
	changed := func(seq int) func(*screen.Screen) { return func(s *screen.Screen) { s.Changed(seq) } }
	tests := []struct {
		name string
		then []func(*screen.Screen)
		want screen.State
	}{
		{"연결하면 지금 seq 와 가리킨 요소를 바로 준다", nil, screen.State{Seq: 3, Selection: "home:post"}},
		{"늦게 읽으면 마지막 상태만 준다", []func(*screen.Screen){changed(4), pick("home:a"), changed(5), pick("home:b")}, screen.State{Seq: 5, Selection: "home:b"}},
		{"선택을 풀어도 알린다", []func(*screen.Screen){func(s *screen.Screen) { s.Select(nil) }}, screen.State{Seq: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := screen.New()
			s.Changed(3)
			pick("home:post")(s)
			c := s.Connect()
			defer c.Close()
			for _, do := range tt.then {
				do(s)
			}
			if got := <-c.Changes(); got != tt.want || len(c.Changes()) != 0 {
				t.Errorf("Changes = %+v, 남은 것 %d 개; want %+v, 0 개", got, len(c.Changes()), tt.want)
			}
		})
	}
}

func TestSelectFrom(t *testing.T) {
	tests := []struct {
		name string
		was  string
		to   *screen.Address
		want string
	}{
		{"지금 선택이 was 면 바꾼다", "home:post", nil, ""},
		{"그사이 다른 화면이 고른 것은 지우지 않는다", "home:old", nil, "home:post"},
		{"선택이 비어 있을 때만 되살리는 것은 다른 화면이 고른 것을 덮지 않는다", "", parse(t, "home:old"), "home:post"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := screen.New()
			s.Select(parse(t, "home:post"))
			s.SelectFrom(tt.was, tt.to)
			c := s.Connect()
			defer c.Close()
			if got := (<-c.Changes()).Selection; got != tt.want {
				t.Errorf("SelectFrom(%q) 뒤 선택 = %q, want %q", tt.was, got, tt.want)
			}
		})
	}
}

func parse(t *testing.T, address string) *screen.Address {
	t.Helper()
	a, err := screen.ParseAddress(address)
	if err != nil {
		t.Fatal(err)
	}
	return &a
}
