package watch

import (
	"reflect"

	"hunsu/internal/project"
)

// List 는 파일 목록(페이지·디자인 시스템·에셋)이 바뀌었는지 알려준다.
type List struct {
	project *project.Project
	last    project.Listing
}

func NewList(p *project.Project) *List {
	// 지금 목록을 읽지 못하면 다음에 읽을 때 바뀌었다고 알린다. 화면이 목록을 한 번 더 읽을 뿐이다.
	last, _ := p.List()
	return &List{project: p, last: last}
}

// Changed 는 지난번 이후로 목록이 바뀌었는지다. 목록을 읽지 못하면 바뀌지 않은 것으로 본다.
func (l *List) Changed() bool {
	now, err := l.project.List()
	if err != nil || reflect.DeepEqual(now, l.last) {
		return false
	}
	l.last = now
	return true
}
