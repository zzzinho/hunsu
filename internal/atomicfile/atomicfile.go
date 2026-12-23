// Package atomicfile 은 파일을 통째로 바꾼다. 쓰다가 프로세스가 죽어도 이전 내용이나 새 내용만 남는다.
package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path"
)

// Write 는 name 옆의 임시 파일에 쓰고 이름을 바꾼다. 같은 name 을 동시에 쓰면 안 된다.
func Write(root *os.Root, name string, data []byte) error {
	dir, base := path.Split(name)
	temp := dir + "." + base + ".tmp"
	// 지난 실행이 쓰다 죽어 남긴 것일 수 있다.
	if err := root.Remove(temp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := writeSynced(root, temp, data); err != nil {
		return errors.Join(err, root.Remove(temp))
	}
	if err := root.Rename(temp, name); err != nil {
		return errors.Join(err, root.Remove(temp))
	}
	return nil
}

func writeSynced(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Sync(), f.Close())
}
