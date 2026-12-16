package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type operation struct {
	root    string
	path    string
	old     *entry
	new     *snapshot
	hadOld  bool
	backup  string
	created bool
}

func sortedKeys[T any](items map[string]T) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func ensureDirectory(home, dir string) error {
	relative, err := filepath.Rel(home, dir)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("unsafe skills directory %s", dir)
	}
	current := home
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(current, 0700); err != nil {
				return fmt.Errorf("create directory %s: %w", current, err)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect directory %s: %w", current, err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("skills directory must not be a symlink: %s", current)
		}
	}
	return nil
}

func lock(home string) (func() error, error) {
	dir := filepath.Dir(manifestPath(home))
	if err := ensureDirectory(home, dir); err != nil {
		return nil, err
	}
	name := filepath.Join(dir, "skills.lock")
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("skills lock already exists at %s; check for another running operation", name)
		}
		return nil, fmt.Errorf("acquire skills lock %s: %w", name, err)
	}
	if err := file.Close(); err != nil {
		return nil, errors.Join(err, os.Remove(name))
	}
	return func() error { return os.Remove(name) }, nil
}

func inspectOperation(op *operation) error {
	info, err := os.Lstat(op.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect %s: %w", op.path, err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || op.old == nil {
		return fmt.Errorf("skill already exists and is not managed by SimOne: %s", op.path)
	}
	current, err := readSnapshot(op.path)
	if err != nil {
		return err
	}
	if current.hash != op.old.SHA256 {
		return fmt.Errorf("managed skill was modified; refusing to replace or remove: %s", op.path)
	}
	op.hadOld = true
	return nil
}

func rollback(ops []*operation) error {
	var problems []error
	for i := len(ops) - 1; i >= 0; i-- {
		op := ops[i]
		if op.created {
			current, err := readSnapshot(op.path)
			if err != nil || op.new == nil || current.hash != op.new.hash {
				problems = append(problems, fmt.Errorf("cannot safely remove incomplete or modified skill %s", op.path))
				continue
			}
			if err := os.RemoveAll(op.path); err != nil {
				problems = append(problems, fmt.Errorf("remove new skill %s: %w", op.path, err))
				continue
			}
		}
		if op.backup != "" {
			if _, err := os.Lstat(op.path); !errors.Is(err, os.ErrNotExist) {
				problems = append(problems, fmt.Errorf("cannot safely restore skill; backup retained at %s", op.backup))
				continue
			}
			if err := os.Rename(op.backup, op.path); err != nil {
				problems = append(problems, fmt.Errorf("restore skill from %s: %w", op.backup, err))
			}
		}
	}
	return errors.Join(problems...)
}

func apply(home string, ops []*operation, entries map[string]entry) error {
	for _, op := range ops {
		dir := filepath.Dir(op.path)
		if op.new == nil {
			exists, err := existingDirectory(op.root, dir)
			if err != nil {
				return err
			}
			if !exists {
				continue
			}
		} else if err := ensureDirectory(op.root, dir); err != nil {
			return err
		}
		if err := inspectOperation(op); err != nil {
			return err
		}
	}
	var applied []*operation
	fail := func(err error) error {
		return errors.Join(err, rollback(applied))
	}
	for _, op := range ops {
		if op.hadOld {
			backup, err := os.MkdirTemp(filepath.Dir(op.path), ".simone-backup-*")
			if err != nil {
				return fail(fmt.Errorf("reserve skill backup: %w", err))
			}
			if err := os.Remove(backup); err != nil {
				return fail(fmt.Errorf("prepare skill backup: %w", err))
			}
			if err := os.Rename(op.path, backup); err != nil {
				return fail(fmt.Errorf("backup skill %s: %w", op.path, err))
			}
			op.backup = backup
			applied = append(applied, op)
			saved, err := readSnapshot(backup)
			if err != nil || saved.hash != op.old.SHA256 {
				return fail(fmt.Errorf("skill changed while backing it up: %s", op.path))
			}
		} else {
			applied = append(applied, op)
		}
		if op.new != nil {
			if err := os.Mkdir(op.path, 0755); err != nil {
				return fail(fmt.Errorf("create skill %s: %w", op.path, err))
			}
			op.created = true
			if err := op.new.write(op.path); err != nil {
				return fail(err)
			}
			written, err := readSnapshot(op.path)
			if err != nil {
				return fail(fmt.Errorf("verify installed skill %s: %w", op.path, err))
			}
			if written.hash != op.new.hash {
				return fail(fmt.Errorf("installed skill changed during installation: %s", op.path))
			}
		}
	}
	if err := writeManifest(home, entries); err != nil {
		return fail(err)
	}
	var problems []error
	for _, op := range applied {
		if op.backup == "" {
			continue
		}
		saved, err := readSnapshot(op.backup)
		if err != nil || saved.hash != op.old.SHA256 {
			problems = append(problems, fmt.Errorf("skill backup changed; retained at %s", op.backup))
			continue
		}
		if err := os.RemoveAll(op.backup); err != nil {
			problems = append(problems, fmt.Errorf("remove skill backup %s: %w", op.backup, err))
		}
	}
	return errors.Join(problems...)
}
