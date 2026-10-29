package export

import (
	"context"
	"errors"
	"fmt"
	"time"

	"hunsu/internal/project"
	"hunsu/internal/render"
)

var ErrNoRenderer = errors.New("PNG export needs Chrome. Install it and restart hunsu")

// Renderer 는 디자인 페이지를 PNG 로 찍는다. Chrome 이 없으면 nil 이다.
type Renderer interface {
	Screenshot(ctx context.Context, page string, width, maxHeight int) ([]byte, error)
}

// Shot 은 찍을 페이지와 크기, 제한 시간이다. Width 가 0 이면 기본 너비다.
type Shot struct {
	Page      string
	Width     int
	MaxHeight int
	Timeout   time.Duration
}

// PNG 는 페이지를 렌더해 위에서 MaxHeight 까지 찍고, 정한 너비를 함께 돌려준다.
func PNG(ctx context.Context, p *project.Project, renderer Renderer, shot Shot) ([]byte, int, error) {
	if renderer == nil {
		return nil, 0, ErrNoRenderer
	}
	width, err := render.Width(shot.Width)
	if err != nil {
		return nil, 0, err
	}
	if err := p.CheckPage(shot.Page); err != nil {
		return nil, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, shot.Timeout)
	defer cancel()
	png, err := renderer.Screenshot(ctx, shot.Page, width, shot.MaxHeight)
	if errors.Is(err, context.DeadlineExceeded) {
		err = fmt.Errorf("%s did not finish rendering within %s: %w", shot.Page, shot.Timeout, err)
	}
	return png, width, err
}
