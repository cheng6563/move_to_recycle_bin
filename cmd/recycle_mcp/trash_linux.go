package main

import (
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// privateTrashDir 创建或核验仅当前用户能访问的回收站目录。
func privateTrashDir(dir string) error {
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("回收站目录必须归当前用户所有，且仅当前用户可访问：%s", dir)
	}
	return nil
}

// recycleOnMount 按 freedesktop 规范选择挂载点的共享回收站或用户专属回收站。
func recycleOnMount(mount, path, original string) error {
	uid := strconv.Itoa(os.Geteuid())
	shared := filepath.Join(mount, ".Trash")
	if info, err := os.Lstat(shared); err == nil && info.IsDir() && info.Mode()&os.ModeSticky != 0 {
		userTrash := filepath.Join(shared, uid)
		if err := privateTrashDir(userTrash); err == nil {
			return writeTrash(userTrash, path, original)
		} else {
			log.Printf("挂载点共享回收站不可用 目录=%q 错误=%v", userTrash, err)
		}
	}
	return writeTrash(filepath.Join(mount, ".Trash-"+uid), path, original)
}

// writeTrash 写入 .trashinfo，并以同卷重命名移动原目录项。
func writeTrash(root, path, original string) error {
	for _, dir := range []string{root, filepath.Join(root, "files"), filepath.Join(root, "info")} {
		if err := privateTrashDir(dir); err != nil {
			return err
		}
	}
	contents := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n",
		(&url.URL{Path: original}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
	name := filepath.Base(path)
	for suffix := 0; ; suffix++ {
		entry := name
		if suffix != 0 {
			entry += "." + strconv.Itoa(suffix)
		}
		infoPath := filepath.Join(root, "info", entry+".trashinfo")
		index, err := os.OpenFile(infoPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		target := filepath.Join(root, "files", entry)
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			index.Close()
			if cleanup := os.Remove(infoPath); cleanup != nil {
				return errors.Join(err, cleanup)
			}
			if err != nil {
				return err
			}
			continue
		}
		_, writeErr := index.WriteString(contents)
		if err := errors.Join(writeErr, index.Close()); err != nil {
			return errors.Join(err, os.Remove(infoPath))
		}
		log.Printf("移动 Linux 目录项 源=%q 目标=%q 索引=%q", path, target, infoPath)
		if err := os.Rename(path, target); err != nil {
			return errors.Join(err, os.Remove(infoPath))
		}
		return nil
	}
}
