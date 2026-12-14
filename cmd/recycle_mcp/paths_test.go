package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAbsoluteEntryKeepsFinalSymlink(t *testing.T) {
	root := t.TempDir()
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "dir")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(root, "parent-link")
	if err := os.Symlink(dir, parent); err != nil {
		t.Skipf("不能创建目录链接：%v", err)
	}
	link := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "missing"), link); err != nil {
		t.Skipf("不能创建文件链接：%v", err)
	}
	got, err := absoluteEntry(filepath.Join(parent, filepath.Base(link)))
	if err != nil || got != filepath.Join(canonicalRoot, "dir", "dangling") {
		t.Fatalf("路径=%q 错误=%v", got, err)
	}
}
