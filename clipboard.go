package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// CopyToClipboard 尝试将文本复制到剪贴板
// 依次尝试 clip.exe (WSL) → xclip → xsel → 写入文件
func CopyToClipboard(text string) error {
	strategies := []struct {
		name string
		cmd  string
		args []string
	}{
		{"clip.exe (WSL)", "clip.exe", nil},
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

func fallbackToFile(text string) error {
	filename := fmt.Sprintf("commits_%s.txt", time.Now().Format("20060102_150405"))
	if err := os.WriteFile(filename, []byte(text), 0644); err != nil {
		return fmt.Errorf("写入文件失败: %w", err)
	}
	fmt.Printf("  剪贴板不可用，已输出到文件: %s\n", filename)
	return nil
}
