package gui

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// copyToClipboard 使用系统命令把文本写入剪贴板。
// Ebitengine 当前公开 API 不提供剪贴板写入，因此这里按平台调用系统工具。
func copyToClipboard(text string) error {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "windows":
		cmd = exec.Command("powershell", "-NoProfile", "-Command", "$input | Set-Clipboard")
	default:
		if exe, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command(exe, "-selection", "clipboard")
		} else if exe, err := exec.LookPath("xsel"); err == nil {
			cmd = exec.Command(exe, "--clipboard", "--input")
		} else {
			return fmt.Errorf("未找到 xclip 或 xsel，无法写入剪贴板")
		}
	}

	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
