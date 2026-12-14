//go:build windows

package main

import (
	"encoding/base64"
	"fmt"
	"move_to_recycle_bin/trash"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const (
	exitSuccess      = 0
	exitDeleteFailed = 1
	exitInvalidArgs  = 2
)

func notifyFailureAsync(failures []string) {
	if len(failures) == 0 {
		return
	}

	title := fmt.Sprintf("移入回收站失败 (%d 个文件)", len(failures))
	nl := string(rune(10))
	body := strings.Join(failures, nl)
	if len(failures) > 3 {
		body = strings.Join(failures[:3], nl) + nl + fmt.Sprintf("...及其他 %d 个项目", len(failures)-3)
	}

	safeTitle := strings.ReplaceAll(strings.ReplaceAll(title, "&", "&amp;"), "<", "&lt;")
	safeBody := strings.ReplaceAll(strings.ReplaceAll(body, "&", "&amp;"), "<", "&lt;")
	xmlPayload := fmt.Sprintf("<toast><visual><binding template=\"ToastGeneric\"><text>%s</text><text>%s</text></binding></visual></toast>", safeTitle, safeBody)
	b64Xml := base64.StdEncoding.EncodeToString([]byte(xmlPayload))

	psScript := fmt.Sprintf("[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null; [Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null; $xml = New-Object Windows.Data.Xml.Dom.XmlDocument; $xml.LoadXml([System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))); $toast = [Windows.UI.Notifications.ToastNotification]::new($xml); [Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\\WindowsPowerShell\\v1.0\\powershell.exe').Show($toast)", b64Xml)

	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	_ = cmd.Start()
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: rm_win.exe <path1> [path2 ...]")
		fmt.Println("Moves files and directories to the Windows Recycle Bin.")
		fmt.Println("Exit code: 2 (invalid arguments)")
		os.Exit(exitInvalidArgs)
	}

	successCount := 0
	failureCount := 0
	var failureDetails []string
	for _, file := range os.Args[1:] {
		if err := trash.MoveToTrash(file); err != nil {
			fmt.Printf("[FAIL] %s: %v\n", file, err)
			failureCount++
			failureDetails = append(failureDetails, fmt.Sprintf("%s: %v", file, err))
			continue
		}

		fmt.Printf("[OK] %s\n", file)
		successCount++
	}

	exitCode := exitSuccess
	if failureCount > 0 {
		exitCode = exitDeleteFailed
		notifyFailureAsync(failureDetails)
	}
	fmt.Printf("Summary: succeeded=%d, failed=%d, exit_code=%d\n", successCount, failureCount, exitCode)
	os.Exit(exitCode)
}
