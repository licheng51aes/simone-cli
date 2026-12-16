package skills

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type snapshotFile struct {
	path string
	data []byte
	mode fs.FileMode
	dir  bool
}

type snapshot struct {
	files []snapshotFile
	hash  string
}

func readSnapshot(root string) (snapshot, error) {
	var result snapshot
	info, err := os.Lstat(root)
	if err != nil {
		return result, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return result, fmt.Errorf("%s is not a regular directory", root)
	}
	hash := sha256.New()
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported file in skill: %s", path)
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		file := snapshotFile{path: relative, mode: info.Mode().Perm(), dir: info.IsDir()}
		if !file.dir {
			file.data, err = os.ReadFile(path)
			if err != nil {
				return err
			}
		}
		kind := byte('f')
		if file.dir {
			kind = 'd'
		}
		hash.Write([]byte{kind})
		name := []byte(filepath.ToSlash(relative))
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(name)))
		hash.Write(length[:])
		hash.Write(name)
		binary.BigEndian.PutUint64(length[:], uint64(len(file.data)))
		hash.Write(length[:])
		hash.Write(file.data)
		result.files = append(result.files, file)
		return nil
	})
	if err != nil {
		return snapshot{}, fmt.Errorf("read skill %s: %w", root, err)
	}
	result.hash = hex.EncodeToString(hash.Sum(nil))
	return result, nil
}

func (s snapshot) write(root string) error {
	for _, file := range s.files {
		path := filepath.Join(root, file.path)
		if file.dir {
			if err := os.Mkdir(path, 0755); err != nil {
				return fmt.Errorf("create skill directory %s: %w", path, err)
			}
			continue
		}
		mode := fs.FileMode(0644)
		if file.mode&0111 != 0 {
			mode = 0755
		}
		if err := os.WriteFile(path, file.data, mode); err != nil {
			return fmt.Errorf("write skill file %s: %w", path, err)
		}
	}
	return nil
}
