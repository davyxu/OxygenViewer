package server

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

var pickerMu sync.Mutex

// pickPath 调用系统原生对话框让用户选择目录或文件。
// 如果当前环境没有可用对话框，前端仍可手动输入路径。
func pickPath(kind string) (string, error) {
	pickerMu.Lock()
	defer pickerMu.Unlock()

	switch runtime.GOOS {
	case "darwin":
		return pickPathDarwin(kind)
	case "windows":
		return pickPathWindows(kind)
	default:
		return pickPathLinux(kind)
	}
}

func pickPathDarwin(kind string) (string, error) {
	script := `POSIX path of (choose folder with prompt "选择纹理目录")`
	if kind == "file" {
		script = `POSIX path of (choose file with prompt "选择 tag JSON 文件")`
	}

	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return "", fmt.Errorf("已取消选择或系统未授权: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func pickPathWindows(kind string) (string, error) {
	var script string

	if kind == "dir" {
		script = `Add-Type -AssemblyName System.Windows.Forms
$folder = New-Object System.Windows.Forms.FolderBrowserDialog
$folder.Description = "选择纹理目录"
if ($folder.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { Write-Output $folder.SelectedPath }`
	} else {
		script = `Add-Type -AssemblyName System.Windows.Forms
$dialog = New-Object System.Windows.Forms.OpenFileDialog
$dialog.Title = "选择 tag JSON 文件"
$dialog.Filter = "JSON 文件|*.json|所有文件|*.*"
if ($dialog.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { Write-Output $dialog.FileName }`
	}

	out, err := exec.Command("powershell", "-NoProfile", "-STA", "-Command", script).Output()
	if err != nil {
		return "", fmt.Errorf("已取消选择或 PowerShell 调用失败: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func pickPathLinux(kind string) (string, error) {
	if exe, err := exec.LookPath("zenity"); err == nil {
		args := []string{"--file-selection"}
		if kind == "dir" {
			args = append(args, "--directory", "--title=选择纹理目录")
		} else {
			args = append(args, "--title=选择 tag JSON 文件", "--file-filter=*.json")
		}
		out, err := exec.Command(exe, args...).Output()
		if err != nil {
			return "", fmt.Errorf("已取消选择或 zenity 调用失败: %w", err)
		}
		return strings.TrimSpace(string(out)), nil
	}

	if exe, err := exec.LookPath("kdialog"); err == nil {
		args := []string{}
		if kind == "dir" {
			args = []string{"--getexistingdirectory", ".", "--title", "选择纹理目录"}
		} else {
			args = []string{"--getopenfilename", ".", "*.json", "--title", "选择 tag JSON 文件"}
		}
		out, err := exec.Command(exe, args...).Output()
		if err != nil {
			return "", fmt.Errorf("已取消选择或 kdialog 调用失败: %w", err)
		}
		return strings.TrimSpace(string(out)), nil
	}

	return "", fmt.Errorf("未找到 zenity 或 kdialog，请手动输入路径")
}
