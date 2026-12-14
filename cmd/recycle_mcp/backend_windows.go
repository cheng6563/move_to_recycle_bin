package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unsafe"
)

var protectedPath = regexp.MustCompile(`(?i)^[a-z]:([\\/]users([\\/][^\\/]+)?|[\\/]windows([\\/].*)?)?$`)

type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	window     uintptr
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instance   uintptr
	idList     uintptr
	class      *uint16
	classKey   uintptr
	hotKey     uint32
	icon       uintptr
	process    syscall.Handle
}

// elevate 用 ShellExecuteExW 启动带 UAC 清单的回收程序，并读取退出码。
func elevate(exe string, paths []string) (uint32, error) {
	args := make([]string, len(paths))
	for i, path := range paths {
		args[i] = syscall.EscapeArg(path)
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	params, err := syscall.UTF16PtrFromString(strings.Join(args, " "))
	if err != nil {
		return 0, err
	}
	info := shellExecuteInfo{mask: 0x40, verb: verb, file: file, parameters: params}
	info.size = uint32(unsafe.Sizeof(info))
	shellExecuteEx := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteExW")
	log.Printf("调用 Windows 回收程序 程序=%q 路径=%q", exe, paths)
	ok, _, callErr := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return 0, callErr
	}
	if info.process == 0 {
		return 0, fmt.Errorf("Windows 未返回回收程序的进程句柄")
	}
	defer syscall.CloseHandle(info.process)
	status, err := syscall.WaitForSingleObject(info.process, 20000)
	if err != nil {
		return 0, err
	}
	if status != syscall.WAIT_OBJECT_0 {
		return 0, fmt.Errorf("等待 Windows 回收程序失败，状态=%d", status)
	}
	var code uint32
	if err := syscall.GetExitCodeProcess(info.process, &code); err != nil {
		return 0, err
	}
	log.Printf("Windows 回收程序结束 退出码=%d", code)
	return code, nil
}

// recycle 校验目录项，提权执行并逐项确认移动结果。
func recycle(paths []string) batchResult {
	results := make([]itemResult, len(paths))
	var targets []string
	for i, input := range paths {
		if input == "" {
			results[i] = outcome(input, 2, "路径必须为非空字符串")
			continue
		}
		path, err := absoluteEntry(input)
		if err != nil {
			results[i] = outcome(input, 1, err.Error())
			continue
		}
		if protectedPath.MatchString(strings.TrimRight(strings.TrimPrefix(path, `\\?\`), "\\/ .")) {
			results[i] = outcome(path, 1, "拒绝移动系统或用户根目录")
			continue
		}
		if _, err := os.Lstat(path); err != nil {
			results[i] = outcome(path, 1, err.Error())
			continue
		}
		results[i].Path = path
		targets = append(targets, path)
	}
	if len(targets) == 0 {
		return summarize(results)
	}
	self, err := os.Executable()
	var code uint32
	if err == nil {
		code, err = elevate(filepath.Join(filepath.Dir(self), "rm_win.exe"), targets)
	}
	for i, result := range results {
		if result.Message != "" {
			continue
		}
		if err != nil {
			results[i] = outcome(result.Path, 3, fmt.Sprintf("Windows 回收程序执行失败：%v", err))
		} else if _, checkErr := os.Lstat(result.Path); os.IsNotExist(checkErr) {
			results[i] = outcome(result.Path, 0, "已移入 Windows 回收站")
		} else {
			results[i] = outcome(result.Path, 1, fmt.Sprintf("Windows 未移动该路径，后端退出码=%d", code))
		}
	}
	return summarize(results)
}
