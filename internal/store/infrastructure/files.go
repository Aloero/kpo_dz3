package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type LocalFiles struct{ root string }

func NewLocalFiles(root string) (*LocalFiles, error) {
	return &LocalFiles{root}, os.MkdirAll(root, 0700)
}

func (f *LocalFiles) path(id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", errors.New("invalid artifact ID")
	}
	return filepath.Join(f.root, id), nil
}

func (f *LocalFiles) Save(id string, b []byte) error {
	p, e := f.path(id)
	if e != nil {
		return e
	}

	tmp, e := os.CreateTemp(f.root, ".upload-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())

	if _, e = tmp.Write(b); e != nil {
		tmp.Close()
		return e
	}
	if e = tmp.Sync(); e != nil {
		tmp.Close()
		return e
	}
	if e = tmp.Close(); e != nil {
		return e
	}

	return os.Rename(tmp.Name(), p)
}

func (f *LocalFiles) Read(id string) ([]byte, error) {
	p, e := f.path(id)
	if e != nil {
		return nil, e
	}
	return os.ReadFile(p)
}

func (f *LocalFiles) Delete(id string) error {
	p, e := f.path(id)
	if e != nil {
		return e
	}
	e = os.Remove(p)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}
