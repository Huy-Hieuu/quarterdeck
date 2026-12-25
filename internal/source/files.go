package source

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sort"
	"syscall"
)

const maxFile = 4 << 20

// OpenRegular opens a file without waiting for a pipe writer. A root confines
// name to that directory; a nil root is for paths supplied by the operator.
func OpenRegular(root *os.Root, name string) (*os.File, os.FileInfo, error) {
	open := os.OpenFile
	if root != nil {
		open = root.OpenFile
	}
	f, err := open(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err == nil && fi.Mode().IsRegular() {
		return f, fi, nil
	}
	f.Close()
	if err == nil {
		err = fmt.Errorf("%s: not a regular file", name)
	}
	return nil, nil, err
}

// ReadLocalFile reads an operator-configured file with the adapter size limit.
func ReadLocalFile(path string) ([]byte, error) {
	f, fi, err := OpenRegular(nil, path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readSmall(f, fi)
}

// ReadTail reads a file that only grows. Of one that is too large it gives the
// last part, from the start of a line.
func ReadTail(path string) ([]byte, error) {
	f, fi, err := OpenRegular(nil, path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi.Size() <= maxFile {
		return readSmall(f, fi)
	}
	if _, err := f.Seek(-maxFile, io.SeekEnd); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile))
	_, b, _ = bytes.Cut(b, []byte("\n"))
	return b, err
}

// ReadInside reads at most limit bytes of a file inside a home. name is
// relative to the home. Links that lead out of the home are refused.
func ReadInside(home, name string, limit int64) ([]byte, error) {
	root, err := os.OpenRoot(home + "/") // the slash refuses a pipe instead of waiting for it
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, _, err := OpenRegular(root, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

func readSmall(f *os.File, fi os.FileInfo) ([]byte, error) {
	if fi.Size() > maxFile {
		return nil, ErrTooBig
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if len(b) > maxFile {
		return nil, ErrTooBig
	}
	return b, err
}

func readDir(root *os.Root, name string) ([]os.DirEntry, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const maxEntries = 16384
	entries, err := f.ReadDir(maxEntries + 1)
	if len(entries) > maxEntries {
		return nil, fmt.Errorf("%s: too many directory entries", name)
	}
	if err != nil && err != io.EOF {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, nil
}
