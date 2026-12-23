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
	frame := func(width float64) screen.Frame { return screen.Frame{Width: width} }
	problem := []screen.Problem{{File: "frames/home.html", Message: "문제"}}
	tests := []struct {
		name    string
		reports []screen.Report
		frames  []string
		want    screen.Report
		wantErr error
	}{
		{"보고에 없는 프레임은 앞의 보고에서 이어 쓴다",
			[]screen.Report{{Seq: 1, Frames: map[string]screen.Frame{"home": frame(1), "feed": frame(1)}}, {Seq: 2, Frames: map[string]screen.Frame{"home": frame(2)}}},
			[]string{"home", "feed"}, screen.Report{Seq: 2, Frames: map[string]screen.Frame{"home": frame(2), "feed": frame(1)}}, nil},
		{"문제는 마지막 보고의 것만 남는다",
			[]screen.Report{{Seq: 1, Problems: problem}, {Seq: 2}},
			nil, screen.Report{Seq: 2, Frames: map[string]screen.Frame{}}, nil},
		{"프로젝트에서 없어진 프레임은 버린다",
			[]screen.Report{{Seq: 1, Frames: map[string]screen.Frame{"home": frame(1), "feed": frame(1)}}, {Seq: 2}},
			[]string{"home"}, screen.Report{Seq: 2, Frames: map[string]screen.Frame{"home": frame(1)}}, nil},
		{"지금보다 오래된 seq 의 보고도 받아 둔다",
			[]screen.Report{{Seq: 1, Problems: problem}},
			nil, screen.Report{Seq: 1, Problems: problem, Frames: map[string]screen.Frame{}}, nil},
		{"늦은 화면의 보고는 앞선 화면의 보고를 덮지 않는다",
			[]screen.Report{{Seq: 2}, {Seq: 1, Problems: problem}},
			nil, screen.Report{Seq: 2, Frames: map[string]screen.Frame{}}, nil},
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
	tests := []struct {
		name    string
		changed []int
		want    int
	}{
		{"연결하면 지금 seq 를 바로 준다", nil, 3},
		{"늦게 읽으면 마지막 seq 만 준다", []int{4, 5}, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := screen.New()
			s.Changed(3)
			c := s.Connect()
			defer c.Close()
			for _, seq := range tt.changed {
				s.Changed(seq)
			}
			if got := <-c.Changes(); got != tt.want || len(c.Changes()) != 0 {
				t.Errorf("Changes = %d, 남은 것 %d 개; want %d, 0 개", got, len(c.Changes()), tt.want)
			}
		})
	}
}
