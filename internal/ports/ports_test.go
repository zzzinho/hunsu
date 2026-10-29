package ports_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"hunsu/internal/ports"
)

type result struct {
	port     int
	assigned map[string]int
	failed   bool
}

func TestListen(t *testing.T) {
	tests := []struct {
		name     string
		open     string
		assigned map[string]int
		busy     []int
		rivals   int
		want     result
	}{
		{"처음 연 폴더는 첫 포트를 쓰고 기억한다", "a", nil, nil, 0, result{0, map[string]int{"a": 0}, false}},
		{"기억해 둔 포트를 다시 쓴다", "a", map[string]int{"a": 2}, nil, 0, result{2, map[string]int{"a": 2}, false}},
		{"다른 폴더가 기억해 둔 포트는 건너뛴다", "a", map[string]int{"b": 0}, nil, 0, result{1, map[string]int{"b": 0, "a": 1}, false}},
		{"다른 프로그램이 쓰는 포트는 건너뛴다", "a", nil, []int{0}, 0, result{1, map[string]int{"a": 1}, false}},
		{"기억해 둔 포트를 다른 프로그램이 쓰면 다른 포트로 옮기지 않고 실패한다", "a", map[string]int{"a": 0}, []int{0}, 0, result{0, map[string]int{"a": 0}, true}},
		{"기억해 둔 경로가 심볼릭 링크여도 같은 폴더면 그 포트를 쓴다", "a", map[string]int{"a-link": 2}, nil, 0, result{2, map[string]int{"a-link": 2}, false}},
		{"심볼릭 링크로 처음 연 폴더는 실제 경로로 기억한다", "a-link", nil, nil, 0, result{0, map[string]int{"a": 0}, false}},
		{"없어진 폴더의 포트는 새 폴더가 다시 쓴다", "a", map[string]int{"gone": 0}, nil, 0, result{0, map[string]int{"a": 0}, false}},
		{"여러 폴더를 동시에 처음 열어도 기록이 깨지지 않는다", "a", map[string]int{"a": 0}, nil, 20, result{0, map[string]int{"a": 0}, false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := folders(t, "a", "b")
			if err := os.Symlink(filepath.Join(base, "a"), filepath.Join(base, "a-link")); err != nil {
				t.Fatal(err)
			}
			first := freePorts(t, 3+tt.rivals)
			registry := filepath.Join(t.TempDir(), "hunsu", "ports.json")
			if tt.assigned != nil {
				writeRegistry(t, registry, base, tt.assigned, first)
			}
			for _, offset := range tt.busy {
				occupy(t, first+offset)
			}
			rivals := folders(t, make([]string, tt.rivals)...)
			var wg sync.WaitGroup
			errs := make([]error, tt.rivals)
			for i := range tt.rivals {
				wg.Go(func() {
					ln, err := ports.Listen(registry, filepath.Join(rivals, fmt.Sprint(i)), first)
					if err == nil {
						t.Cleanup(func() { ln.Close() })
					}
					errs[i] = err
				})
			}
			ln, err := ports.Listen(registry, filepath.Join(base, tt.open), first)
			wg.Wait()
			got := result{failed: errors.Join(append(errs, err)...) != nil}
			if err == nil {
				defer ln.Close()
				got.port = ln.Addr().(*net.TCPAddr).Port - first
			}
			got.assigned = readRegistry(t, registry, base, first)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Listen() = %+v (error %v), want %+v", got, errors.Join(append(errs, err)...), tt.want)
			}
		})
	}
}

// folders 는 임시 폴더 안에 이름마다 폴더를 만들고 그 경로를 돌려준다. 이름이 비면 순번을 쓴다.
// 맥의 임시 폴더는 심볼릭 링크 아래에 있어 실제 경로로 바꿔 둔다.
func folders(t *testing.T, names ...string) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		if name == "" {
			name = fmt.Sprint(i)
		}
		if err := os.Mkdir(filepath.Join(base, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return base
}

// freePorts 는 n 개가 연달아 비어 있는 포트의 첫 번호를 찾는다.
func freePorts(t *testing.T, n int) int {
	t.Helper()
	for first := 41000; first < 60000; first += 100 {
		free := true
		for port := first; port < first+n && free; port++ {
			ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			free = err == nil
			if free {
				ln.Close()
			}
		}
		if free {
			return first
		}
	}
	t.Fatal("비어 있는 포트가 없다")
	return 0
}

func occupy(t *testing.T, port int) {
	t.Helper()
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
}

// writeRegistry 는 base 안의 폴더 이름과 first 로부터의 차이로 적은 기록을 실제 경로와 포트로 바꿔 쓴다.
func writeRegistry(t *testing.T, path, base string, assigned map[string]int, first int) {
	t.Helper()
	abs := map[string]int{}
	for name, offset := range assigned {
		abs[filepath.Join(base, name)] = first + offset
	}
	data, _ := json.Marshal(abs)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// readRegistry 는 writeRegistry 의 반대다. 동시에 연 다른 폴더(base 밖)는 어느 기록이 남을지 정해져 있지 않아 빼고 읽는다.
func readRegistry(t *testing.T, path, base string, first int) map[string]int {
	t.Helper()
	abs := map[string]int{}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]int{}
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &abs); err != nil {
		t.Fatalf("기록이 깨졌다: %v\n%s", err, data)
	}
	assigned := map[string]int{}
	for dir, port := range abs {
		if name, ok := strings.CutPrefix(dir, base+string(filepath.Separator)); ok {
			assigned[name] = port - first
		}
	}
	return assigned
}
