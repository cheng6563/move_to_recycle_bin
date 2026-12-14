package main

import (
	"os"
	"path/filepath"
)

// absoluteEntry 解析父目录，并保留最终目录项的符号链接。
func absoluteEntry(path string) (string, error) {
	// filepath.Abs 会先消掉 ..，因此先逐级解析原始父路径。
	absolute := filepath.IsAbs(path)
	if !absolute && filepath.VolumeName(path) == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		if len(path) != 0 && os.IsPathSeparator(path[0]) {
			path = filepath.VolumeName(cwd) + path
		} else {
			path = cwd + string(filepath.Separator) + path
		}
	} else if !absolute {
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return "", err
		}
	}
	for len(path) > len(filepath.VolumeName(path))+1 && os.IsPathSeparator(path[len(path)-1]) {
		path = path[:len(path)-1]
	}
	parent, name := filepath.Split(path)
	if name == "." || name == ".." || name == "" {
		return filepath.EvalSymlinks(path)
	}
	base, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, name), nil
}
