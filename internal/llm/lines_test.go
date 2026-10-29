package llm_test

import (
	"reflect"
	"testing"

	"hunsu/internal/llm"
)

func TestLines(t *testing.T) {
	tests := []struct {
		name   string
		writes []string
		want   []string
	}{
		{"줄마다 넘긴다", []string{"a\nb\n"}, []string{"a", "b"}},
		{"나뉘어 온 줄은 이어 붙여 한 줄로 넘긴다", []string{"a", "b\n"}, []string{"ab"}},
		{"줄바꿈이 오지 않은 마지막 조각은 넘기지 않는다", []string{"a\nb"}, []string{"a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			w := llm.Lines(func(line []byte) { got = append(got, string(line)) })
			for _, s := range tt.writes {
				if n, err := w.Write([]byte(s)); n != len(s) || err != nil {
					t.Fatalf("Write(%q) = %d, %v", s, n, err)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Lines 가 넘긴 줄 = %q, want %q", got, tt.want)
			}
		})
	}
}
