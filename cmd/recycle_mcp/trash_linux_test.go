package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxTrashMovesLinkAndWritesIndex(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	t.Setenv("XDG_DATA_HOME", data)
	source := filepath.Join(root, "source.txt")
	if err := os.WriteFile(source, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "some name#.txt")
	if err := os.Symlink(source, link); err != nil {
		t.Fatal(err)
	}
	if err := recycleLinux(root, link); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("移动后仍可读取原链接：%v", err)
	}
	recycled := filepath.Join(data, "Trash", "files", filepath.Base(link))
	if target, err := os.Readlink(recycled); err != nil || target != source {
		t.Fatalf("回收项不是原链接：%q %v", target, err)
	}
	if contents, err := os.ReadFile(source); err != nil || string(contents) != "keep" {
		t.Fatalf("链接目标被修改：%q %v", contents, err)
	}
	index := filepath.Join(data, "Trash", "info", filepath.Base(link)+".trashinfo")
	info, err := os.ReadFile(index)
	if err != nil || !strings.Contains(string(info), "/some%20name%23.txt\n") {
		t.Fatalf("回收站索引缺少编码后的原始路径：%q %v", info, err)
	}
}
