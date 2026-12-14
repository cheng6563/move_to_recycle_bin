//go:build windows

package trash

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
)

// RandomString 生成固定长度的随机大写字母数字字符串
func RandomString(n int) string {
	const letters = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	b := make([]byte, n)
	rand.Seed(time.Now().UnixNano())
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}

// WriteIFile 针对 Windows 10/11 生成 $I 索引文件
func WriteIFile(iFilePath string, originalPath string, fileSize int64, deletedAt time.Time) error {
	// 转换为 UTF-16LE 包含 '\0'
	targetPathUtf16 := utf16.Encode([]rune(originalPath + "\x00"))

	buf := new(bytes.Buffer)

	// 1. 版本号 (8 字节 INT64) -> Version 2 对应 Windows 10
	if err := binary.Write(buf, binary.LittleEndian, int64(2)); err != nil {
		return err
	}

	// 2. 文件大小 (8 字节 INT64)
	if err := binary.Write(buf, binary.LittleEndian, fileSize); err != nil {
		return err
	}

	// 3. 删除时间 (8 字节 INT64, FILETIME: 自 1601-01-01 以来的 100 纳秒数)
	filetime := deletedAt.UnixNano()/100 + 116444736000000000
	if err := binary.Write(buf, binary.LittleEndian, filetime); err != nil {
		return err
	}

	// 4. 路径长度 (4 字节 INT32) - 包含 '\0' 的 UTF16 字符数
	pathLen := int32(len(targetPathUtf16))
	if err := binary.Write(buf, binary.LittleEndian, pathLen); err != nil {
		return err
	}

	// 5. UTF-16LE 原路径
	for _, utf16Char := range targetPathUtf16 {
		if err := binary.Write(buf, binary.LittleEndian, utf16Char); err != nil {
			return err
		}
	}

	// 写入文件
	return os.WriteFile(iFilePath, buf.Bytes(), 0644)
}

// MoveToTrash 将指定目录项移入系统原生的 $Recycle.Bin 中。
func MoveToTrash(srcPath string) error {
	absSrc, err := filepath.Abs(srcPath)
	if err != nil {
		return fmt.Errorf("cannot resolve absolute path: %w", err)
	}

	info, err := os.Lstat(absSrc)
	if err != nil {
		return fmt.Errorf("cannot access path (it may not exist or permission may be denied): %w", err)
	}

	vol := filepath.VolumeName(absSrc)
	if vol == "" {
		return fmt.Errorf("cannot identify drive for path: %s", absSrc)
	}

	// 获取当前执行用户的 SID
	u, err := user.Current()
	if err != nil {
		return fmt.Errorf("cannot get the current user's SID: %w", err)
	}
	sid := u.Uid

	// 系统原生回收站路径: 盘符:\$Recycle.Bin\SID
	recycleBinPath := filepath.Join(vol+"\\", "$Recycle.Bin", sid)

	// 这里要确保目录存在且具有系统隐藏属性（通常系统自带，但如果是首次该盘使用需检查）
	if err := os.MkdirAll(recycleBinPath, 0755); err != nil {
		return fmt.Errorf("cannot create Recycle Bin SID directory: %w", err)
	}

	// 为回收站目录设置隐藏和系统属性（忽略错误因为有时权限不足修改）
	if ptr, err := syscall.UTF16PtrFromString(recycleBinPath); err == nil {
		_ = syscall.SetFileAttributes(ptr, syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM)
	}
	if bPtr, err := syscall.UTF16PtrFromString(filepath.Join(vol+"\\", "$Recycle.Bin")); err == nil {
		_ = syscall.SetFileAttributes(bPtr, syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM)
	}

	ext := filepath.Ext(absSrc)
	randStr := RandomString(6)

	// 目标文件名：$R + 随机字符串 + 后缀
	destFullName := "$R" + randStr + ext
	destPath := filepath.Join(recycleBinPath, destFullName)

	// 索引文件名：$I + 随机字符串 + 后缀
	iFullName := "$I" + randStr + ext
	iFilePath := filepath.Join(recycleBinPath, iFullName)

	// 1. 生成并写入 $I 文件（如果已经存在同名，则重新生成名字预防万一，虽然概率极小）
	if _, err := os.Stat(iFilePath); err == nil {
		// 简单的防碰撞
		randStr = RandomString(6) + "R"
		destPath = filepath.Join(recycleBinPath, "$R"+randStr+ext)
		iFilePath = filepath.Join(recycleBinPath, "$I"+randStr+ext)
	}

	if err := WriteIFile(iFilePath, absSrc, info.Size(), time.Now()); err != nil {
		return fmt.Errorf("cannot create Recycle Bin index file: %w", err)
	}

	// 2. 尝试将进程锁定的 EXE 文件同卷“重命名”入回收站目录（核心绕过机制）
	if err := os.Rename(absSrc, destPath); err != nil {
		// Remove the index file because the move did not happen.
		_ = os.Remove(iFilePath)
		if !strings.EqualFold(filepath.VolumeName(absSrc), filepath.VolumeName(destPath)) {
			return fmt.Errorf("cross-drive moves are not supported (%s to %s)", vol, filepath.VolumeName(destPath))
		}
		return fmt.Errorf("move was rejected by Windows: %w", err)
	}

	return nil
}
