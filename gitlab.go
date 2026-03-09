package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type GitLabClient struct {
	BaseURL      string
	Token        string
	HTTPClient   *http.Client
	Username     string          // 当前认证用户的用户名
	PrimaryEmail string          // 主 email，用于 API author 查询
	UserEmails   map[string]bool // 所有 email，用于本地兜底过滤
}

type Project struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	PathWithNamespace string `json:"path_with_namespace"`
}

type Commit struct {
	ID             string `json:"id"`
	ShortID        string `json:"short_id"`
	Title          string `json:"title"`
	Message        string `json:"message"`
	AuthorName     string `json:"author_name"`
	AuthorEmail    string `json:"author_email"`
	CommittedDate  string `json:"committed_date"`
	ProjectName    string `json:"-"`
	ProjectPath    string `json:"-"`
	Diff           string `json:"-"`
}

type DiffFile struct {
	OldPath string `json:"old_path"`
	NewPath string `json:"new_path"`
	Diff    string `json:"diff"`
}

func NewGitLabClient(baseURL, token string) *GitLabClient {
	return &GitLabClient{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// FetchCurrentUser 获取当前认证用户信息，设置 Username 和 UserEmails
func (c *GitLabClient) FetchCurrentUser(ctx context.Context) error {
	body, _, err := c.doRequest(ctx, "/user", nil)
	if err != nil {
		return fmt.Errorf("获取当前用户失败: %w", err)
	}
	var user struct {
		Username string `json:"username"`
		Name     string `json:"name"`
		Email    string `json:"email"`
	}
	if err := json.Unmarshal(body, &user); err != nil {
		return fmt.Errorf("解析用户信息失败: %w", err)
	}
	c.Username = user.Username
	c.PrimaryEmail = user.Email
	c.UserEmails = map[string]bool{
		strings.ToLower(user.Email): true,
	}

	// 获取用户所有绑定的 email
	emailBody, _, err := c.doRequest(ctx, "/user/emails", nil)
	if err == nil {
		var emails []struct {
			Email string `json:"email"`
		}
		if json.Unmarshal(emailBody, &emails) == nil {
			for _, e := range emails {
				c.UserEmails[strings.ToLower(e.Email)] = true
			}
		}
	}

	fmt.Printf("当前用户: %s (%s)\n", user.Name, user.Username)
	return nil
}

func (c *GitLabClient) doRequest(ctx context.Context, path string, query url.Values) ([]byte, http.Header, error) {
	u := c.BaseURL + "/api/v4" + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("PRIVATE-TOKEN", c.Token)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, nil, fmt.Errorf("API 返回 %d: %s", resp.StatusCode, string(body))
	}

	return body, resp.Header, nil
}

func (c *GitLabClient) fetchAllPages(ctx context.Context, path string, query url.Values) ([]json.RawMessage, error) {
	var all []json.RawMessage
	page := 1

	for {
		q := url.Values{}
		for k, v := range query {
			q[k] = v
		}
		q.Set("per_page", "100")
		q.Set("page", strconv.Itoa(page))

		body, header, err := c.doRequest(ctx, path, q)
		if err != nil {
			return nil, err
		}

		var items []json.RawMessage
		if err := json.Unmarshal(body, &items); err != nil {
			return nil, fmt.Errorf("解析 JSON 数组失败: %w", err)
		}

		if len(items) == 0 {
			break
		}
		all = append(all, items...)

		nextPage := header.Get("X-Next-Page")
		if nextPage == "" {
			break
		}
		page, _ = strconv.Atoi(nextPage)
		if page == 0 {
			break
		}
	}

	return all, nil
}

// ResolveProjects 根据参数解析要查询的项目列表
func (c *GitLabClient) ResolveProjects(ctx context.Context, group string, projects []string) ([]Project, error) {
	if group != "" {
		return c.listGroupProjects(ctx, group)
	}
	if len(projects) > 0 {
		return c.resolveProjectRefs(ctx, projects)
	}
	return c.listMembershipProjects(ctx)
}

func (c *GitLabClient) listGroupProjects(ctx context.Context, group string) ([]Project, error) {
	groupID := url.PathEscape(group)
	query := url.Values{"include_subgroups": {"true"}}
	items, err := c.fetchAllPages(ctx, "/groups/"+groupID+"/projects", query)
	if err != nil {
		return nil, fmt.Errorf("获取 group %q 项目列表失败: %w", group, err)
	}
	return unmarshalProjects(items)
}

func (c *GitLabClient) listMembershipProjects(ctx context.Context) ([]Project, error) {
	query := url.Values{"membership": {"true"}}
	items, err := c.fetchAllPages(ctx, "/projects", query)
	if err != nil {
		return nil, fmt.Errorf("获取用户项目列表失败: %w", err)
	}
	return unmarshalProjects(items)
}

func (c *GitLabClient) resolveProjectRefs(ctx context.Context, refs []string) ([]Project, error) {
	var result []Project
	for _, ref := range refs {
		var projectID string
		if _, err := strconv.Atoi(ref); err == nil {
			projectID = ref
		} else {
			projectID = url.PathEscape(ref)
		}

		body, _, err := c.doRequest(ctx, "/projects/"+projectID, nil)
		if err != nil {
			return nil, fmt.Errorf("获取项目 %q 信息失败: %w", ref, err)
		}

		var p Project
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, fmt.Errorf("解析项目 %q 失败: %w", ref, err)
		}
		result = append(result, p)
	}
	return result, nil
}

// FetchCommitsForDate 获取项目在指定日期当前用户的 commits
func (c *GitLabClient) FetchCommitsForDate(ctx context.Context, project Project, date time.Time) ([]Commit, error) {
	since := date.Format("2006-01-02") + "T00:00:00Z"
	until := date.Format("2006-01-02") + "T23:59:59Z"

	query := url.Values{
		"since": {since},
		"until": {until},
		"all":   {"true"},
	}
	// 服务端按 author email 过滤，只拉自己的 commits
	if c.PrimaryEmail != "" {
		query.Set("author", c.PrimaryEmail)
	}

	projectID := strconv.Itoa(project.ID)
	items, err := c.fetchAllPages(ctx, "/projects/"+projectID+"/repository/commits", query)
	if err != nil {
		return nil, fmt.Errorf("获取项目 %s commits 失败: %w", project.PathWithNamespace, err)
	}

	var commits []Commit
	for _, raw := range items {
		var cm Commit
		if err := json.Unmarshal(raw, &cm); err != nil {
			continue
		}
		// 兜底：本地再按 email 过滤一次（防止 API author 匹配不精确）
		if len(c.UserEmails) > 0 && !c.UserEmails[strings.ToLower(cm.AuthorEmail)] {
			continue
		}
		cm.ProjectName = project.Name
		cm.ProjectPath = project.PathWithNamespace
		commits = append(commits, cm)
	}

	return commits, nil
}

// FetchCommitDiff 获取单个 commit 的 diff
func (c *GitLabClient) FetchCommitDiff(ctx context.Context, projectID int, sha string) (string, error) {
	pid := strconv.Itoa(projectID)
	body, _, err := c.doRequest(ctx, "/projects/"+pid+"/repository/commits/"+sha+"/diff", nil)
	if err != nil {
		return "", err
	}

	var files []DiffFile
	if err := json.Unmarshal(body, &files); err != nil {
		return "", fmt.Errorf("解析 diff 失败: %w", err)
	}

	var sb strings.Builder
	for _, f := range files {
		if f.OldPath == f.NewPath {
			sb.WriteString("--- " + f.OldPath + "\n")
		} else {
			sb.WriteString("--- " + f.OldPath + " -> " + f.NewPath + "\n")
		}
		sb.WriteString(f.Diff)
		sb.WriteString("\n")
	}

	return sb.String(), nil
}

// FetchAllCommitsWithDiffs 并发获取所有项目的 commits 和 diff
func (c *GitLabClient) FetchAllCommitsWithDiffs(ctx context.Context, projects []Project, date time.Time) ([]Commit, error) {
	// 第一步：并发获取所有项目的 commits
	type commitResult struct {
		commits []Commit
		err     error
	}

	commitsCh := make(chan commitResult, len(projects))
	sem := make(chan struct{}, 30) // 项目级并发限制

	bar := NewBar(len(projects), "获取 commits")

	var wg sync.WaitGroup
	for _, p := range projects {
		wg.Add(1)
		go func(proj Project) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			commits, err := c.FetchCommitsForDate(ctx, proj, date)
			commitsCh <- commitResult{commits, err}
			bar.Add(1)
		}(p)
	}

	wg.Wait()
	close(commitsCh)

	var allCommits []Commit
	for result := range commitsCh {
		if result.err != nil {
			fmt.Printf("  警告: %v\n", result.err)
			continue
		}
		allCommits = append(allCommits, result.commits...)
	}

	if len(allCommits) == 0 {
		return nil, nil
	}

	// 第二步：并发获取所有 commits 的 diff
	diffBar := NewBar(len(allCommits), "获取 diffs  ")
	diffSem := make(chan struct{}, 50) // diff 级并发限制
	var diffWg sync.WaitGroup
	var mu sync.Mutex

	for i := range allCommits {
		diffWg.Add(1)
		go func(idx int) {
			defer diffWg.Done()
			diffSem <- struct{}{}
			defer func() { <-diffSem }()

			commit := &allCommits[idx]
			diff, err := c.FetchCommitDiff(ctx, c.findProjectID(projects, commit.ProjectPath), commit.ID)
			if err != nil {
				mu.Lock()
				fmt.Printf("\n  警告: 获取 %s diff 失败: %v\n", commit.ShortID, err)
				mu.Unlock()
			} else {
				mu.Lock()
				commit.Diff = diff
				mu.Unlock()
			}
			diffBar.Add(1)
		}(i)
	}

	diffWg.Wait()
	return allCommits, nil
}

func (c *GitLabClient) findProjectID(projects []Project, path string) int {
	for _, p := range projects {
		if p.PathWithNamespace == path {
			return p.ID
		}
	}
	return 0
}

func unmarshalProjects(items []json.RawMessage) ([]Project, error) {
	var projects []Project
	for _, raw := range items {
		var p Project
		if err := json.Unmarshal(raw, &p); err != nil {
			continue
		}
		projects = append(projects, p)
	}
	return projects, nil
}
