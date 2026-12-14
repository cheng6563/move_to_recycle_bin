package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

type windowsEntry struct {
	index  int
	path   string
	target string
}

// mountPoint 读取当前挂载表，找出包含该路径的最深挂载点。
func mountPoint(path string) (string, error) {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return "", err
	}
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, "\\")
	best := "/"
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		mount := unescape.Replace(fields[4])
		if len(mount) > len(best) && (path == mount || strings.HasPrefix(path, mount+"/")) {
			best = mount
		}
	}
	return best, nil
}

// translateWSL 转换父目录并拼回最终目录项。挂载点本身直接转换。
func translateWSL(wslpath, path string) (string, error) {
	original := filepath.Dir(path)
	mount, err := mountPoint(path)
	if err != nil {
		return "", err
	}
	if mount == path {
		original = path
	}
	log.Printf("调用 WSL 路径转换 程序=%q 路径=%q", wslpath, original)
	output, err := exec.Command(wslpath, "-w", original).Output()
	log.Printf("WSL 路径转换完成 输出=%q 错误=%v", output, err)
	if err != nil {
		return "", err
	}
	translated := strings.TrimSuffix(strings.TrimSuffix(string(output), "\n"), "\r")
	if original != path {
		translated = strings.TrimRight(translated, "\\/") + "\\" + filepath.Base(path)
	}
	if len(translated) >= 3 && translated[1] == ':' && (translated[2] == '\\' || translated[2] == '/') {
		return translated, nil
	}
	return "", nil
}

// recycleWSL 将 Windows 卷的批次交给同目录的 Windows Go MCP。
func recycleWSL(entries []windowsEntry, results []itemResult) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	exe := filepath.Join(filepath.Dir(self), "recycle_mcp.exe")
	var call toolCall
	call.Name = toolName
	for _, entry := range entries {
		call.Arguments.Paths = append(call.Arguments.Paths, entry.target)
	}
	params, err := json.Marshal(call)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(request{ID: json.RawMessage("1"), Method: "tools/call", Params: params})
	if err != nil {
		return err
	}
	cmd := exec.Command(exe)
	cmd.Stdin = bytes.NewReader(append(payload, '\n'))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	log.Printf("调用 Windows MCP 程序=%q 请求=%s", exe, payload)
	output, err := cmd.Output()
	log.Printf("Windows MCP 调用完成 输出=%q 错误流=%q 错误=%v", output, stderr.String(), err)
	if err != nil {
		return err
	}
	var reply struct {
		Result toolReply `json:"result"`
	}
	if err := json.Unmarshal(output, &reply); err != nil {
		return err
	}
	if len(reply.Result.Content) != 1 {
		return fmt.Errorf("Windows MCP 返回了无效内容")
	}
	var batch batchResult
	if err := json.Unmarshal([]byte(reply.Result.Content[0].Text), &batch); err != nil {
		return err
	}
	if len(batch.Results) != len(entries) {
		return fmt.Errorf("Windows MCP 返回的结果数与请求不符")
	}
	for i, entry := range entries {
		result := batch.Results[i]
		result.Path = entry.path
		results[entry.index] = result
	}
	return nil
}

// recycle 将 Linux 文件写入 Linux 回收站，并将 Windows 卷上的文件转发给 Windows。
func recycle(paths []string) batchResult {
	results := make([]itemResult, len(paths))
	home, err := os.UserHomeDir()
	if err == nil {
		home, err = filepath.EvalSymlinks(home)
	}
	if err != nil {
		for i, path := range paths {
			results[i] = outcome(path, 3, err.Error())
		}
		return summarize(results)
	}
	wslpath, _ := exec.LookPath("wslpath")
	var windows []windowsEntry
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
		if path == home || path == "/" {
			results[i] = outcome(path, 1, "拒绝移动 Linux 根目录或当前用户家目录")
			continue
		}
		if _, err := os.Lstat(path); err != nil {
			results[i] = outcome(path, 1, err.Error())
			continue
		}
		if wslpath != "" {
			target, err := translateWSL(wslpath, path)
			if err != nil {
				results[i] = outcome(path, 3, err.Error())
				continue
			}
			if target != "" {
				windows = append(windows, windowsEntry{i, path, target})
				continue
			}
		}
		if err := recycleLinux(home, path); err != nil {
			results[i] = outcome(path, 1, err.Error())
		} else {
			results[i] = outcome(path, 0, "已移入 Linux 回收站")
		}
	}
	if len(windows) != 0 {
		if err := recycleWSL(windows, results); err != nil {
			for _, entry := range windows {
				results[entry.index] = outcome(entry.path, 3, fmt.Sprintf("Windows 回收站调用失败：%v", err))
			}
		}
	}
	return summarize(results)
}

// recycleLinux 优先同卷重命名到用户回收站，跨卷时改用源挂载点下的回收站。
func recycleLinux(home, path string) error {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(dataHome) {
		dataHome = filepath.Join(home, ".local", "share")
	}
	if err := os.MkdirAll(dataHome, 0700); err != nil {
		return err
	}
	err := writeTrash(filepath.Join(dataHome, "Trash"), path, path)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	mount, err := mountPoint(path)
	if err != nil {
		return err
	}
	if mount == path {
		return fmt.Errorf("拒绝移动挂载点：%s", path)
	}
	relative, err := filepath.Rel(mount, path)
	if err != nil {
		return err
	}
	return recycleOnMount(mount, path, relative)
}
