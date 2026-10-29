package export_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"hunsu/internal/export"
	"hunsu/internal/project"
	"hunsu/internal/project/projecttest"
)

func TestHTML(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		page    string
		want    string
		wantErr error
	}{
		{"design.css 링크를 그 내용을 담은 style 태그로 바꾼다",
			map[string]string{"a.html": `<link rel="stylesheet" href="design.css"><p>a</p>`, "design.css": "p{color:red}"},
			"a.html", "<style>\np{color:red}\n</style><p>a</p>", nil},
		{"에셋 경로를 data URI 로 바꾼다",
			map[string]string{"a.html": `<img src="assets/logo.png">`, "assets/logo.png": "PNG"},
			"a.html", `<img src="data:image/png;base64,UE5H">`, nil},
		{"디자인 시스템 CSS 안의 에셋도 data URI 로 바꾼다",
			map[string]string{"a.html": `<link href="design.css" rel="stylesheet">`, "design.css": "@font-face{src:url(assets/a.woff2)}", "assets/a.woff2": "F"},
			"a.html", "<style>\n@font-face{src:url(data:font/woff2;base64,Rg==)}\n</style>", nil},
		{"퍼센트 인코딩되거나 ./ 로 시작하는 에셋 경로도 찾는다",
			map[string]string{"a.html": `<img src="./assets/my%20logo.png">`, "assets/my logo.png": "PNG"},
			"a.html", `<img src="data:image/png;base64,UE5H">`, nil},
		{"이름에 공백·괄호가 있는 에셋도 바꾼다",
			map[string]string{"a.html": `<img src="assets/Screen Shot (1).png"><i style="background:url('assets/logo%20(1).png')"></i>`, "assets/Screen Shot (1).png": "PNG", "assets/logo (1).png": "PNG"},
			"a.html", `<img src="data:image/png;base64,UE5H"><i style="background:url('data:image/png;base64,UE5H')"></i>`, nil},
		{"다른 주소 안의 assets 경로와 본문 글자는 바꾸지 않는다",
			map[string]string{"a.html": `<img src="https://cdn.test/assets/logo.png"><p>assets/logo.png 를 올린다</p>`, "assets/logo.png": "PNG"},
			"a.html", `<img src="https://cdn.test/assets/logo.png"><p>assets/logo.png 를 올린다</p>`, nil},
		{"없는 에셋 경로는 그대로 둔다",
			map[string]string{"a.html": `<img src="assets/none.png">`},
			"a.html", `<img src="assets/none.png">`, nil},
		{"페이지가 아니면 내보내지 않는다",
			map[string]string{"design.css": "p{}"},
			"design.css", "", project.ErrNotPage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, _ := projecttest.New(t, tt.files)
			got, err := export.HTML(p, tt.page)
			if string(got) != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("HTML(%q) = %q, %v; want %q, %v", tt.page, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestZIP(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"디자인 시스템, 페이지, 에셋을 담고 .hunsu 와 그 밖의 파일은 뺀다",
			map[string]string{"design.css": "c", "a.html": "a", "assets/logo.png": "l", "notes.txt": "n", ".hunsu/session": "s"},
			[]string{"design.css", "a.html", "assets/logo.png"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, _ := projecttest.New(t, tt.files)
			var buf bytes.Buffer
			if err := export.ZIP(&buf, p); err != nil {
				t.Fatal(err)
			}
			r, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range r.File {
				got = append(got, f.Name)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ZIP 항목 = %v, want %v", got, tt.want)
			}
		})
	}
}

type fakeRenderer struct{}

func (fakeRenderer) Screenshot(_ context.Context, page string, width, maxHeight int) ([]byte, error) {
	return fmt.Appendf(nil, "%s@%dx%d", page, width, maxHeight), nil
}

type slowRenderer struct{}

func (slowRenderer) Screenshot(ctx context.Context, _ string, _, _ int) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestPNG(t *testing.T) {
	tests := []struct {
		name      string
		renderer  export.Renderer
		shot      export.Shot
		want      string
		wantWidth int
		wantErr   error
	}{
		{"페이지를 렌더해 찍고 정한 너비를 알려준다", fakeRenderer{}, export.Shot{Page: "a.html", MaxHeight: 4000, Timeout: time.Second}, "a.html@1280x4000", 1280, nil},
		{"Chrome 이 없으면 찍지 않고 이유를 알린다", nil, export.Shot{Page: "a.html", Timeout: time.Second}, "", 0, export.ErrNoRenderer},
		{"페이지가 아니면 찍지 않는다", fakeRenderer{}, export.Shot{Page: "notes.txt", Timeout: time.Second}, "", 0, project.ErrNotPage},
		{"제한 시간 안에 찍지 못하면 멈춘다", slowRenderer{}, export.Shot{Page: "a.html", Timeout: time.Millisecond}, "", 1280, context.DeadlineExceeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, _ := projecttest.New(t, map[string]string{"a.html": "a", "notes.txt": "n"})
			got, width, err := export.PNG(t.Context(), p, tt.renderer, tt.shot)
			if string(got) != tt.want || width != tt.wantWidth || !errors.Is(err, tt.wantErr) {
				t.Errorf("PNG(%+v) = %q, %d, %v; want %q, %d, %v", tt.shot, got, width, err, tt.want, tt.wantWidth, tt.wantErr)
			}
		})
	}
}
