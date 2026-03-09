package main

import (
	"fmt"
	"strings"
)

// FormatOutput 按预算策略格式化所有 commits
// 策略：先全量输出 commit msg，剩余预算平均分配给每个 commit 的 diff
func FormatOutput(commits []Commit, limit int) string {
	if len(commits) == 0 {
		return "指定日期没有找到任何提交。\n"
	}

	// 第一步：构建所有 commit 的 message 区块
	var msgParts []string
	for _, c := range commits {
		header := fmt.Sprintf("[%s] %s - %s - %s",
			c.ProjectPath, shortSHA(c.ID), c.AuthorName, formatDate(c.CommittedDate))
		part := header + "\n" + strings.TrimSpace(c.Message) + "\n---"
		msgParts = append(msgParts, part)
	}

	msgSection := "=== COMMIT MESSAGES ===\n\n" + strings.Join(msgParts, "\n") + "\n"
	msgLen := len([]rune(msgSection))

	// 如果 msg 就已经超过上限，截断 msg 并返回
	if msgLen >= limit {
		runes := []rune(msgSection)
		return string(runes[:limit-20]) + "\n... (msg 已截断)\n"
	}

	// 第二步：计算 diff 预算
	diffBudget := limit - msgLen
	diffHeader := "\n=== COMMIT DIFFS ===\n\n"
	diffBudget -= len([]rune(diffHeader))

	if diffBudget <= 0 {
		return msgSection
	}

	// 统计有 diff 的 commit 数量
	commitsWithDiff := 0
	for _, c := range commits {
		if c.Diff != "" {
			commitsWithDiff++
		}
	}

	if commitsWithDiff == 0 {
		return msgSection
	}

	perCommitBudget := diffBudget / commitsWithDiff

	// 每个 commit diff 区块的固定开销（header + footer）
	overheadPerCommit := 40 // 预估 header/footer 字符数
	actualDiffBudget := perCommitBudget - overheadPerCommit
	if actualDiffBudget < 50 {
		actualDiffBudget = 50 // 最少给 50 个字符
	}

	// 第三步：构建 diff 区块
	var diffParts []string
	for _, c := range commits {
		if c.Diff == "" {
			continue
		}

		diffLabel := fmt.Sprintf("[%s] %s DIFF:", c.ProjectPath, shortSHA(c.ID))
		truncatedDiff := truncateRunes(c.Diff, actualDiffBudget)
		wasTruncated := len([]rune(c.Diff)) > actualDiffBudget

		part := diffLabel + "\n" + truncatedDiff
		if wasTruncated {
			part += "\n... (diff 已截断)"
		}
		part += "\n==="
		diffParts = append(diffParts, part)
	}

	diffSection := diffHeader + strings.Join(diffParts, "\n")

	return msgSection + diffSection + "\n"
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

func formatDate(dateStr string) string {
	// GitLab 返回 ISO 8601，提取日期时间部分
	if len(dateStr) >= 19 {
		return dateStr[:10] + " " + dateStr[11:19]
	}
	return dateStr
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}
