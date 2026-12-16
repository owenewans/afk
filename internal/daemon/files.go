package daemon

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/owenewans/afk/internal/proto"
)

// filePut stores a file a client attaches, a chunk at a time: the first call
// names it and gets its path back, the following ones append to that path.
func (d *Daemon) filePut(p proto.FilePutParams) (proto.FilePutResult, error) {
	root := filepath.Join(d.Paths.Home, "files")
	path := p.Path
	if path == "" {
		if err := os.MkdirAll(root, 0o700); err != nil {
			return proto.FilePutResult{}, err
		}
		dir, err := os.MkdirTemp(root, "")
		if err != nil {
			return proto.FilePutResult{}, err
		}
		name := filepath.Base(p.Name)
		if name == "." || name == ".." || name == "/" {
			name = "file"
		}
		path = filepath.Join(dir, name)
	} else if filepath.Clean(path) != path || filepath.Dir(filepath.Dir(path)) != root {
		return proto.FilePutResult{}, errors.New("not an attachment")
	}
	flags := os.O_WRONLY | os.O_APPEND
	if p.Path == "" {
		flags |= os.O_CREATE | os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return proto.FilePutResult{}, err
	}
	_, err = f.Write(p.Data)
	if e := f.Close(); err == nil {
		err = e
	}
	return proto.FilePutResult{Path: path}, err
}
