package history

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"time"

	"hunsu/internal/project"
)

var ErrNoVersion = errors.New("no such version")

const (
	versionsDir  = "versions"
	keepVersions = 100
	filesDir     = "files"
	metaFile     = "meta.json"
	thumbFile    = "thumb.png"
)

// Thumbnailer 는 페이지의 썸네일 PNG 를 만든다.
type Thumbnailer func(page string) ([]byte, error)

// Note 는 버전을 남긴 까닭이다. Kind 는 남기는 쪽이 정하고, 화면이 Kind 에 맞는 문구로 바꾼다.
// Text 는 요청 내용, Ref 는 관련 번호(복원한 버전, 안)다.
type Note struct {
	Kind string `json:"kind"`
	Text string `json:"text,omitempty"`
	Ref  int    `json:"ref,omitempty"`
}

type Version struct {
	ID   int       `json:"id"`
	Time time.Time `json:"time"`
	Note
	Page  string `json:"page"`
	Thumb bool   `json:"thumb"`
	Hash  string `json:"hash"`
}

// Timeline 은 디자인 파일 전체의 저장본(버전)을 시간순으로 남긴다. 에셋은 넣지 않는다.
type Timeline struct {
	project *project.Project
	state   *os.Root
	thumb   Thumbnailer
}

// thumb 가 nil 이면 썸네일 없이 남긴다.
func NewTimeline(p *project.Project, thumb Thumbnailer) (*Timeline, error) {
	state, err := p.State()
	if err != nil {
		return nil, err
	}
	return &Timeline{project: p, state: state, thumb: thumb}, nil
}

// Keep 은 지금 상태를 버전으로 남긴다. 디자인 파일이 없거나 직전 버전과 같으면 남기지 않고 false 다.
func (t *Timeline) Keep(note Note, page string) (bool, error) {
	kept, err := t.keep(note, page)
	if err != nil {
		return false, err
	}
	return kept, t.prune()
}

// keep 은 오래된 버전을 지우지 않고 남긴다.
func (t *Timeline) keep(note Note, page string) (bool, error) {
	listing, err := t.project.List()
	if err != nil || len(listing.Files()) == 0 {
		return false, err
	}
	names, err := numbered(t.state, versionsDir)
	if err != nil {
		return false, err
	}
	now, err := digest(t.project, nil)
	if err != nil {
		return false, err
	}
	if len(names) > 0 {
		if latest, err := t.meta(names[len(names)-1]); err == nil && latest.Hash == now {
			return false, nil
		}
	}
	// Chrome 은 길게는 20초 걸린다. 파일을 먼저 복사하면 찍는 동안 바뀐 내용이 이 버전에 없는데,
	// 곧이어 되돌리기·복원이 그 내용을 덮어써 말없이 사라진다.
	png := t.thumbnail(page)
	id := next(names)
	dir := path.Join(versionsDir, id)
	// 반쯤 남긴 버전 폴더가 있으면 그것을 직전 버전으로 보고 비교해, 같은 내용을 다시 남긴다.
	discard := func(err error) (bool, error) { return false, errors.Join(err, t.state.RemoveAll(dir)) }
	hash, err := capture(t.project, t.state, path.Join(dir, filesDir))
	if err != nil {
		return discard(err)
	}
	number, _ := strconv.Atoi(id)
	v := Version{ID: number, Time: time.Now(), Note: note, Page: page, Hash: hash}
	if png != nil {
		v.Thumb = t.state.WriteFile(path.Join(dir, thumbFile), png, 0o644) == nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return discard(err)
	}
	if err := t.state.WriteFile(path.Join(dir, metaFile), data, 0o644); err != nil {
		return discard(err)
	}
	return true, nil
}

func (t *Timeline) prune() error {
	names, err := numbered(t.state, versionsDir)
	if err != nil {
		return err
	}
	return prune(t.state, versionsDir, names, keepVersions)
}

// 썸네일은 보기 좋으라고 두는 것이다. 만들지 못해도 버전은 남긴다.
func (t *Timeline) thumbnail(page string) []byte {
	if t.thumb == nil || page == "" {
		return nil
	}
	png, err := t.thumb(page)
	if err != nil {
		return nil
	}
	return png
}

// List 는 최신 버전부터 돌려준다.
func (t *Timeline) List() ([]Version, error) {
	names, err := numbered(t.state, versionsDir)
	if err != nil {
		return nil, err
	}
	versions := []Version{}
	for _, n := range slices.Backward(names) {
		if v, err := t.meta(n); err == nil {
			versions = append(versions, v)
		}
	}
	return versions, nil
}

func (t *Timeline) Version(id int) (Version, error) {
	v, err := t.meta(name(id))
	if errors.Is(err, fs.ErrNotExist) {
		return Version{}, ErrNoVersion
	}
	return v, err
}

// Restore 는 지금 상태를 before 로 남긴 뒤 버전 id 의 파일로 돌아간다. page 는 before 의 대표 페이지다.
// 오래된 버전은 복원한 뒤에 지운다. 먼저 지우면 버전이 꽉 찼을 때 가장 오래된 버전으로 돌아갈 수 없다.
func (t *Timeline) Restore(id int, before Note, page string) error {
	if _, err := t.Version(id); err != nil {
		return err
	}
	if _, err := t.keep(before, page); err != nil {
		return err
	}
	if err := restore(t.project, t.state, path.Join(versionsDir, name(id), filesDir)); err != nil {
		return err
	}
	return t.prune()
}

func (t *Timeline) Thumbnail(id int) ([]byte, error) {
	return t.state.ReadFile(path.Join(versionsDir, name(id), thumbFile))
}

func (t *Timeline) meta(id string) (Version, error) {
	data, err := t.state.ReadFile(path.Join(versionsDir, id, metaFile))
	if err != nil {
		return Version{}, err
	}
	var v Version
	err = json.Unmarshal(data, &v)
	return v, err
}
