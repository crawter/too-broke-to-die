// Copyright (C) 2026 crawter
// All rights reserved.

package packaging

import (
	"bytes"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
)

var (
	_ fs.FS          = (*bundleFS)(nil)
	_ fs.ReadDirFile = (*bundleFile)(nil)
	_ fs.FileInfo    = bundleInfo{}
	_ fs.DirEntry    = bundleInfo{}
)

// bundleFS exposes precisely the selected immutable bytes to the content loader.
type bundleFS struct {
	files map[string]entry
}

func (filesystem *bundleFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if file, ok := filesystem.files[name]; ok {
		return &bundleFile{Reader: bytes.NewReader(file.data), info: bundleInfo{name: path.Base(name), size: int64(len(file.data)), mode: file.mode}}, nil
	}
	prefix := name + "/"
	if name == "." {
		prefix = ""
	}
	children := make(map[string]bundleInfo)
	for filename, file := range filesystem.files {
		rest, ok := strings.CutPrefix(filename, prefix)
		if !ok {
			continue
		}
		child, _, directory := strings.Cut(rest, "/")
		info := bundleInfo{name: child, size: int64(len(file.data)), mode: file.mode}
		if directory {
			info.mode, info.size = fs.ModeDir|0755, 0
		}
		children[child] = info
	}
	if len(children) == 0 {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	names := make([]string, 0, len(children))
	for child := range children {
		names = append(names, child)
	}
	sort.Strings(names)
	entries := make([]fs.DirEntry, 0, len(names))
	for _, child := range names {
		entries = append(entries, children[child])
	}
	return &bundleFile{Reader: bytes.NewReader(nil), info: bundleInfo{name: path.Base(name), mode: fs.ModeDir | 0755}, children: entries}, nil
}

type bundleFile struct {
	*bytes.Reader
	info     bundleInfo
	children []fs.DirEntry
	offset   int
}

func (file *bundleFile) Stat() (fs.FileInfo, error) { return file.info, nil }
func (file *bundleFile) Close() error               { return nil }
func (file *bundleFile) ReadDir(count int) ([]fs.DirEntry, error) {
	if !file.info.IsDir() {
		return nil, fs.ErrInvalid
	}
	if count > 0 && file.offset >= len(file.children) {
		return nil, io.EOF
	}
	end := len(file.children)
	if count > 0 {
		end = min(end, file.offset+count)
	}
	result := file.children[file.offset:end]
	file.offset = end
	return result, nil
}

type bundleInfo struct {
	name string
	size int64
	mode fs.FileMode
}

func (info bundleInfo) Name() string               { return info.name }
func (info bundleInfo) Size() int64                { return info.size }
func (info bundleInfo) Mode() fs.FileMode          { return info.mode }
func (info bundleInfo) ModTime() time.Time         { return time.Unix(0, 0) }
func (info bundleInfo) IsDir() bool                { return info.mode.IsDir() }
func (info bundleInfo) Sys() any                   { return nil }
func (info bundleInfo) Type() fs.FileMode          { return info.mode.Type() }
func (info bundleInfo) Info() (fs.FileInfo, error) { return info, nil }
