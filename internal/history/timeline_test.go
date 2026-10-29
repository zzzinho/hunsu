package history_test

import (
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"testing"

	"hunsu/internal/history"
	"hunsu/internal/project"
	"hunsu/internal/project/projecttest"
)

// camera 는 썸네일을 찍는 Chrome 대역이다. nil 이면 Chrome 이 없다.
type camera struct {
	broken bool
	// during 은 찍는 동안 다른 쪽(외부 에이전트 등)이 고친 파일이다.
	during files
}

func (c *camera) thumbnailer(t *testing.T, p *project.Project) history.Thumbnailer {
	if c == nil {
		return nil
	}
	return func(page string) ([]byte, error) {
		if c.during != nil {
			setFiles(t, p, c.during)
		}
		if c.broken {
			return nil, errors.New("Chrome 없음")
		}
		return []byte("thumb:" + page), nil
	}
}

// newTimeline 은 kept 를 차례로 버전으로 남긴 타임라인이다. 버전 이름은 순서(1, 2, …)다.
// 남기지 못하는 상태(읽을 수 없는 파일)도 있으므로 남기다 생긴 오류는 넘긴다.
func newTimeline(t *testing.T, cam *camera, kept []files) (*project.Project, *history.Timeline) {
	t.Helper()
	p, _ := projecttest.New(t, nil)
	timeline, err := history.NewTimeline(p, cam.thumbnailer(t, p))
	must(t, err)
	for i, state := range kept {
		setFiles(t, p, state)
		timeline.Keep(history.Note{Kind: "request", Text: fmt.Sprint(i + 1)}, "a.html")
	}
	return p, timeline
}

// summaries 는 버전 목록을 "번호:이름:대표 페이지:썸네일" 로 줄인다.
func summaries(t *testing.T, timeline *history.Timeline) []string {
	t.Helper()
	versions, err := timeline.List()
	must(t, err)
	var out []string
	for _, v := range versions {
		out = append(out, fmt.Sprintf("%d:%s:%s:%v", v.ID, v.Text, v.Page, v.Thumb))
	}
	return out
}

// numberedSummaries 는 newTimeline 이 남긴 버전 from 부터 to 까지의 요약이다.
func numberedSummaries(from, to int) []string {
	var out []string
	for id := from; id >= to; id-- {
		out = append(out, fmt.Sprintf("%d:%d:a.html:false", id, id))
	}
	return out
}

func TestTimeline_Keep(t *testing.T) {
	tests := []struct {
		name     string
		camera   *camera
		kept     []files
		now      files
		want     bool
		wantList []string
		wantErr  error
	}{
		{"지금 상태를 이름·대표 페이지와 함께 새 버전으로 남긴다", nil, nil, files{"a.html": "1"}, true, []string{"1:새:a.html:false"}, nil},
		{"직전 버전과 내용이 같으면 남기지 않는다", nil, []files{{"a.html": "1"}}, files{"a.html": "1"}, false, []string{"1:1:a.html:false"}, nil},
		{"디자인 파일이 하나도 없으면 남기지 않는다", nil, nil, files{}, false, nil, nil},
		{"대표 페이지의 썸네일을 함께 남긴다", &camera{}, nil, files{"a.html": "1"}, true, []string{"1:새:a.html:true"}, nil},
		{"썸네일을 만들지 못해도 버전은 남긴다", &camera{broken: true}, nil, files{"a.html": "1"}, true, []string{"1:새:a.html:false"}, nil},
		{"100개를 넘으면 오래된 버전부터 지운다", nil, manyStates(100), files{"a.html": "새"}, true, append([]string{"101:새:a.html:false"}, numberedSummaries(100, 2)...), nil},
		{"읽을 수 없는 디자인 파일이 있으면 남기지 않는다", nil, nil, files{"a.html": "1", "b.html": unreadable}, false, nil, fs.ErrPermission},
		{"남기다 실패한 버전은 직전 버전으로 보지 않는다", nil, []files{{"a.html": "1"}, {"a.html": "1", "b.html": unreadable}}, files{"a.html": "1"}, false, []string{"1:1:a.html:false"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, timeline := newTimeline(t, tt.camera, tt.kept)
			setFiles(t, p, tt.now)
			got, err := timeline.Keep(history.Note{Kind: "request", Text: "새"}, "a.html")
			if list := summaries(t, timeline); got != tt.want || !errors.Is(err, tt.wantErr) || !reflect.DeepEqual(list, tt.wantList) {
				t.Errorf("Keep() = %v, %v, 목록 %q; want %v, %v, %q", got, err, list, tt.want, tt.wantErr, tt.wantList)
			}
		})
	}
}

func TestTimeline_List(t *testing.T) {
	tests := []struct {
		name string
		kept []files
		want []string
	}{
		{"최신 버전부터 돌려준다", []files{{"a.html": "1"}, {"a.html": "2"}}, []string{"2:2:a.html:false", "1:1:a.html:false"}},
		{"버전이 없으면 비어 있다", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, timeline := newTimeline(t, nil, tt.kept)
			if got := summaries(t, timeline); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("List() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTimeline_Restore(t *testing.T) {
	tests := []struct {
		name    string
		camera  *camera
		kept    []files
		now     files
		id      int
		want    files
		wantErr error
	}{
		{"버전의 파일로 돌아간다", nil, []files{{"a.html": "1"}}, files{"a.html": "2"}, 1, files{"a.html": "1"}, nil},
		{"그 버전 뒤에 생긴 페이지는 지운다", nil, []files{{"a.html": "1"}}, files{"a.html": "1", "b.html": "새 페이지"}, 1, files{"a.html": "1"}, nil},
		{"없는 버전은 복원하지 않는다", nil, []files{{"a.html": "1"}}, files{"a.html": "2"}, 7, files{"a.html": "2"}, history.ErrNoVersion},
		{"버전이 100개여도 가장 오래된 버전으로 돌아간다", nil, manyStates(100), files{"a.html": "지금"}, 1, files{"a.html": "0"}, nil},
		{"썸네일을 찍는 동안 바뀐 파일까지 그 버전으로 돌아간다", &camera{during: files{"a.html": "찍는 동안 고침"}}, []files{{"a.html": "1"}}, files{"a.html": "2"}, 1, files{"a.html": "찍는 동안 고침"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, timeline := newTimeline(t, tt.camera, tt.kept)
			setFiles(t, p, tt.now)
			err := timeline.Restore(tt.id, history.Note{Kind: "before-restore"}, "a.html")
			if got := readFiles(t, p); !errors.Is(err, tt.wantErr) || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Restore(%d) 후 파일 = %v, error = %v; want %v, %v", tt.id, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestTimeline_Thumbnail(t *testing.T) {
	tests := []struct {
		name    string
		camera  *camera
		want    string
		wantErr error
	}{
		{"버전을 남길 때 찍은 썸네일을 준다", &camera{}, "thumb:a.html", nil},
		{"썸네일 없이 남긴 버전은 썸네일이 없다고 알린다", nil, "", fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, timeline := newTimeline(t, tt.camera, []files{{"a.html": "1"}})
			got, err := timeline.Thumbnail(1)
			if string(got) != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("Thumbnail(1) = %q, %v; want %q, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
