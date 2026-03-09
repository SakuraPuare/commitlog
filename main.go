package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"
)

type stringSlice []string

func (s *stringSlice) String() string { return fmt.Sprintf("%v", *s) }
func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func main() {
	var (
		gitlabURL string
		token     string
		dateStr   string
		group     string
		projects  stringSlice
		limit     int
		output    string
	)

	flag.StringVar(&gitlabURL, "url", "", "GitLab 实例地址 (必填)")
	flag.StringVar(&token, "token", "", "GitLab Private Token (必填)")
	flag.StringVar(&dateStr, "date", time.Now().Format("2006-01-02"), "日期，格式 YYYY-MM-DD")
	flag.StringVar(&group, "group", "", "Group ID 或路径，拉取该组下所有项目")
	flag.Var(&projects, "project", "项目 ID 或路径 (可多次指定)")
	flag.IntVar(&limit, "limit", 50000, "总输出字符上限")
	flag.StringVar(&output, "output", "", "输出到文件路径 (可选)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "用法: gitlab-commit-exporter [选项]\n\n")
		fmt.Fprintf(os.Stderr, "从 GitLab 导出指定日期的所有提交，格式化后复制到剪贴板。\n\n")
		fmt.Fprintf(os.Stderr, "项目选择 (三选一):\n")
		fmt.Fprintf(os.Stderr, "  不指定 --project 和 --group: 获取当前用户参与的所有项目\n")
		fmt.Fprintf(os.Stderr, "  --group <id/path>:            获取该 group 下所有项目\n")
		fmt.Fprintf(os.Stderr, "  --project <id/path>:          指定项目 (可多次使用)\n\n")
		fmt.Fprintf(os.Stderr, "选项:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	if gitlabURL == "" || token == "" {
		fmt.Fprintln(os.Stderr, "错误: --url 和 --token 为必填参数")
		flag.Usage()
		os.Exit(1)
	}

	date, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: 无效的日期格式 %q，请使用 YYYY-MM-DD\n", dateStr)
		os.Exit(1)
	}

	ctx := context.Background()
	client := NewGitLabClient(gitlabURL, token)

	// 1. 解析项目列表
	fmt.Printf("正在解析项目列表...\n")
	projectList, err := client.ResolveProjects(ctx, group, projects)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}

	if len(projectList) == 0 {
		fmt.Println("没有找到任何项目。")
		os.Exit(0)
	}

	fmt.Printf("找到 %d 个项目，正在获取 %s 的提交...\n", len(projectList), date.Format("2006-01-02"))

	// 2. 获取所有 commits 和 diff
	commits, err := client.FetchAllCommitsWithDiffs(ctx, projectList, date)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}

	if len(commits) == 0 {
		fmt.Println("指定日期没有找到任何提交。")
		os.Exit(0)
	}

	fmt.Printf("共获取 %d 个提交，正在格式化...\n", len(commits))

	// 3. 格式化输出
	result := FormatOutput(commits, limit)
	resultLen := len([]rune(result))
	fmt.Printf("输出文本: %d 字符 (上限 %d)\n", resultLen, limit)

	// 4. 输出到文件 (如果指定)
	if output != "" {
		if err := os.WriteFile(output, []byte(result), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "写入文件失败: %v\n", err)
		} else {
			fmt.Printf("已输出到文件: %s\n", output)
		}
	}

	// 5. 复制到剪贴板
	if err := CopyToClipboard(result); err != nil {
		fmt.Fprintf(os.Stderr, "剪贴板操作失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("完成!")
}
