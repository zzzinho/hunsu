package screen_test

import (
	"errors"
	"strings"
	"testing"

	"hunsu/internal/screen"
)

func TestParseAddress(t *testing.T) {
	long := "home:" + strings.Repeat("a/", 253)
	tests := []struct {
		name    string
		address string
		wantErr error
	}{
		{"프레임 자체를 가리킨다", "02-extended:", nil},
		{"프레임의 인스턴스를 / 로 잇는다", "02-extended:post/react-0", nil},
		{"컴포넌트 안의 노드를 # 로 잇는다", "02-extended:post/react-0#chip", nil},
		{"컴포넌트 안의 컴포넌트로 이어 들어간다", "02-extended:post#badge#label", nil},
		{"512자까지 받는다", long + "a", nil},
		{"512자를 넘으면 거부한다", long + "aa", screen.ErrInvalidAddress},
		{"프레임이 없으면 거부한다", "post#chip", screen.ErrInvalidAddress},
		{"프레임 이름의 규칙에 맞지 않으면 거부한다", "../home:post", screen.ErrInvalidAddress},
		{"이름에 쓸 수 없는 글자는 거부한다", "home:post chip", screen.ErrInvalidAddress},
		{"빈 이름은 거부한다", "home:post//chip", screen.ErrInvalidAddress},
		{"노드 뒤의 인스턴스는 거부한다", "home:post#badge/label", screen.ErrInvalidAddress},
		{"인스턴스 없이 노드만 있으면 거부한다", "home:#label", screen.ErrInvalidAddress},
		{"64자를 넘는 이름은 거부한다", "home:" + strings.Repeat("a", 65), screen.ErrInvalidAddress},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := screen.ParseAddress(tt.address)
			if !errors.Is(err, tt.wantErr) || (err == nil && got.String() != tt.address) {
				t.Errorf("ParseAddress(%q) = %v, %v; want %v", tt.address, got, err, tt.wantErr)
			}
		})
	}
}

func TestAddress_Contains(t *testing.T) {
	tests := []struct {
		name    string
		address string
		path    string
		want    bool
	}{
		{"자기 자신을 담는다", "home:post", "post", true},
		{"아래 인스턴스를 담는다", "home:post", "post/react-0#chip", true},
		{"컴포넌트 안의 노드를 담는다", "home:post", "post#caption", true},
		{"프레임은 모두 담는다", "home:", "post#caption", true},
		{"앞 글자만 같은 요소는 담지 않는다", "home:react-1", "react-10", false},
		{"위의 요소는 담지 않는다", "home:post#caption", "post", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := screen.ParseAddress(tt.address)
			if err != nil {
				t.Fatal(err)
			}
			if got := a.Contains(tt.path); got != tt.want {
				t.Errorf("%q.Contains(%q) = %v, want %v", tt.address, tt.path, got, tt.want)
			}
		})
	}
}
