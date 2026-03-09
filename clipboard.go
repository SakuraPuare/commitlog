package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// CopyToClipboard 尝试将文本复制到剪贴板
func CopyToClipboard(text string) error {
	if runtime.GOOS == "windows" {
		return copyOnWindows(text)
	}
	return copyOnLinux(text)
}

// copyOnWindows Windows 原生运行：PowerShell 临时文件方式
func copyOnWindows(text string) error {
	tmpFile := filepath.Join(os.TempDir(), "gce_clipboard.txt")
	if err := os.WriteFile(tmpFile, []byte(text), 0644); err != nil {
		return fallbackToFile(text)
	}
	defer os.Remove(tmpFile)

	psCmd := fmt.Sprintf(`Get-Content -Path '%s' -Encoding UTF8 -Raw | Set-Clipboard`, tmpFile)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-Command", psCmd)
	if err := cmd.Run(); err != nil {
		fmt.Printf("  powershell 失败: %v\n", err)
		return fallbackToFile(text)
	}

	fmt.Printf("  已复制到剪贴板 (via powershell)\n")
	return nil
}

// copyOnLinux WSL 或 Linux 原生
func copyOnLinux(text string) error {
	// WSL: 用 powershell.exe + wslpath
	if psPath, err := exec.LookPath("powershell.exe"); err == nil {
		if err := copyViaPowerShellWSL(psPath, text); err == nil {
			return nil
		}
		fmt.Printf("  powershell.exe 失败，尝试其他方式...\n")
	}

	strategies := []struct {
		name string
		cmd  string
		args []string
	}{
		{"xclip", "xclip", []string{"-selection", "clipboard"}},
		{"xsel", "xsel", []string{"--clipboard", "--input"}},
	}

	for _, s := range strategies {
		if _, err := exec.LookPath(s.cmd); err != nil {
			continue
		}
		cmd := exec.Command(s.cmd, s.args...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err != nil {
			fmt.Printf("  %s 失败: %v\n", s.name, err)
			continue
		}
		fmt.Printf("  已复制到剪贴板 (via %s)\n", s.name)
		return nil
	}

	return fallbackToFile(text)
}

// copyViaPowerShellWSL WSL 下写临时文件，wslpath 转路径后 PowerShell 读取
func copyViaPowerShellWSL(psPath, text string) error {
	tmpFile := filepath.Join(os.TempDir(), "gce_clipboard.txt")
	if err := os.WriteFile(tmpFile, []byte(text), 0644); err != nil {
		return err
	}
	defer os.Remove(tmpFile)

	winPath, err := exec.Command("wslpath", "-w", tmpFile).Output()
	if err != nil {
		return err
	}

	psCmd := fmt.Sprintf(`Get-Content -Path '%s' -Encoding UTF8 -Raw | Set-Clipboard`, strings.TrimSpace(string(winPath)))
	cmd := exec.Command(psPath, "-NoProfile", "-Command", psCmd)
	if err := cmd.Run(); err != nil {
		return err
	}

	fmt.Printf("  已复制到剪贴板 (via powershell.exe)\n")
	return nil
}

func fallbackToFile(text string) error {
	filename := fmt.Sprintf("commits_%s.txt", time.Now().Format("20060102_150405"))
	if err := os.WriteFile(filename, []byte(text), 0644); err != nil {
		return fmt.Errorf("写入文件失败: %w", err)
	}
	fmt.Printf("  剪贴板不可用，已输出到文件: %s\n", filename)
	return nil
}
