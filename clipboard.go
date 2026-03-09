package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// CopyToClipboard 尝试将文本复制到剪贴板
// WSL 下优先用 PowerShell（解决 clip.exe 的 UTF-8 乱码问题）
func CopyToClipboard(text string) error {
	// WSL: 用 powershell.exe 通过临时文件传递，确保 UTF-8 中文不乱码
	if psPath, err := exec.LookPath("powershell.exe"); err == nil {
		if err := copyViaPowerShell(psPath, text); err == nil {
			return nil
		}
		fmt.Printf("  powershell.exe 失败，尝试其他方式...\n")
	}

	// Linux 原生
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

	// 全部失败，写入文件
	return fallbackToFile(text)
}

// copyViaPowerShell 写入临时文件后用 PowerShell 以 UTF-8 读取并设置剪贴板
func copyViaPowerShell(psPath, text string) error {
	tmpFile := filepath.Join(os.TempDir(), "gce_clipboard.txt")
	if err := os.WriteFile(tmpFile, []byte(text), 0644); err != nil {
		return err
	}
	defer os.Remove(tmpFile)

	// 将 WSL 路径转换为 Windows 路径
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
