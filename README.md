# commitlog

从自部署 GitLab 导出指定日期当前用户的所有提交，将 commit message 和 diff 按预算策略格式化输出，并复制到剪贴板。

适用于日报生成、commit 日志汇总等场景。

## 功能

- **自动识别当前用户** — 通过 token 获取用户 email，只导出自己的提交
- **灵活的项目选择** — 支持指定 group、多个 project、或默认拉取用户参与的所有项目
- **日期偏移** — 支持 `YYYY-MM-DD` 格式和相对偏移（`-1` 昨天、`-2` 前天、`+1` 明天）
- **智能预算分配** — 在字符上限内优先保留完整 commit message，剩余空间平均分配给 diff
- **高并发** — 项目级 30 并发、diff 级 50 并发，带进度条
- **跨平台剪贴板** — Windows / WSL / Linux 自动适配，失败时 fallback 到文件

## 安装

```bash
# 从源码编译
go install github.com/SakuraPuare/commitlog@latest

# 或者 clone 后编译
git clone https://github.com/SakuraPuare/commitlog.git
cd commitlog
go build -o commitlog .

# 交叉编译 Windows
GOOS=windows GOARCH=amd64 go build -o commitlog.exe .
```

## 使用

```bash
# 基本用法：当前用户所有参与项目，今天的提交
commitlog --url https://gitlab.example.com --token glpat-xxx

# 指定日期
commitlog --url https://gitlab.example.com --token glpat-xxx --date 2026-03-08

# 日期偏移：昨天
commitlog --url https://gitlab.example.com --token glpat-xxx --date -1

# 指定 group 下所有项目
commitlog --url https://gitlab.example.com --token glpat-xxx --group mygroup

# 指定多个项目
commitlog --url https://gitlab.example.com --token glpat-xxx \
  --project mygroup/repo1 --project 123

# 自定义字符上限
commitlog --url https://gitlab.example.com --token glpat-xxx --limit 30000

# 同时输出到文件
commitlog --url https://gitlab.example.com --token glpat-xxx --output output.txt
```

## 参数

| 参数 | 类型 | 必填 | 默认值 | 说明 |
|------|------|------|--------|------|
| `--url` | string | 是 | - | GitLab 实例地址 |
| `--token` | string | 是 | - | GitLab Private Token |
| `--date` | string | 否 | 今天 | 日期 `YYYY-MM-DD` 或偏移量 `+1`/`-1`/`-2` |
| `--group` | string | 否 | - | Group ID 或路径，拉取该组下所有项目 |
| `--project` | string | 否 | - | 项目 ID 或路径，可多次指定 |
| `--limit` | int | 否 | 50000 | 总输出字符上限 |
| `--output` | string | 否 | - | 输出到文件路径 |

## 输出格式

以 5 万字符上限、100 个 commits 为例：

```
=== COMMIT MESSAGES ===

[group/project] abcd1234 - Author - 2026-03-09 10:00:00
feat: add new feature
---
[group/project] efgh5678 - Author - 2026-03-09 11:00:00
fix: resolve bug
---

=== COMMIT DIFFS ===

[group/project] abcd1234 DIFF:
--- src/main.go
@@ -1,3 +1,5 @@
+func newFunction() {
+}
... (diff 已截断)
===
```

- 前面部分是所有 commit 的完整 message（假设占 1 万字符）
- 后面 4 万字符平均分配给 100 个 commit 的 diff，每个约 400 字符，超出截断

## License

MIT
