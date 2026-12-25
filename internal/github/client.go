// Package github provides a zero-dependency GitHub REST API client for branch protection and PRs.
package github

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// PullRequest represents the minimal subset of GitHub PR fields we use.
type PullRequest struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	State   string `json:"state"`
	HTMLURL string `json:"html_url"`
	Head    struct {
		Ref string `json:"ref"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

// Client is a minimal zero-dependency GitHub REST API client.
type Client struct {
	BaseURL    string
	Token      string
	Repo       string // "owner/repo"
	HTTPClient *http.Client
}

// New creates a Client for repo ("owner/repo").
func New(apiURL, token, repo string) *Client {
	if apiURL == "" {
		apiURL = "https://api.github.com"
	}
	return &Client{
		BaseURL: strings.TrimRight(apiURL, "/"),
		Token:   token,
		Repo:    repo,
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *Client) owner() string {
	if parts := strings.SplitN(c.Repo, "/", 2); len(parts) == 2 {
		return parts[0]
	}
	return ""
}

// IsBranchProtected checks whether branch has protection enabled via GitHub REST API.
// Returns (false, nil) on 404 (not protected), or an error if status is unexpected/403.
func (c *Client) IsBranchProtected(branch string) (bool, error) {
	if c.Token == "" || c.Repo == "" {
		return false, fmt.Errorf("missing token or repo")
	}
	endpoint := fmt.Sprintf("%s/repos/%s/branches/%s/protection", c.BaseURL, c.Repo, url.PathEscape(branch))
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return false, err
	}
	c.setHeaders(req)
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return false, fmt.Errorf("branch protection check returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
}

// FindPRs returns pull requests matching headBranch, baseBranch (optional), and state ("open", "closed", "all").
func (c *Client) FindPRs(headBranch, baseBranch, state string) ([]PullRequest, error) {
	if state == "" {
		state = "open"
	}
	q := url.Values{}
	q.Set("state", state)
	if headBranch != "" {
		q.Set("head", c.owner()+":"+headBranch)
	}
	if baseBranch != "" {
		q.Set("base", baseBranch)
	}
	endpoint := fmt.Sprintf("%s/repos/%s/pulls?%s", c.BaseURL, c.Repo, q.Encode())
	var prs []PullRequest
	if err := c.doJSON(http.MethodGet, endpoint, nil, &prs); err != nil {
		return nil, err
	}
	return prs, nil
}

// CreatePR opens a pull request and returns it.
func (c *Client) CreatePR(head, base, title, body string) (*PullRequest, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/pulls", c.BaseURL, c.Repo)
	payload := map[string]any{
		"head":  head,
		"base":  base,
		"title": title,
		"body":  body,
	}
	var pr PullRequest
	if err := c.doJSON(http.MethodPost, endpoint, payload, &pr); err != nil {
		return nil, err
	}
	return &pr, nil
}

// UpdatePR updates a pull request's title and body.
func (c *Client) UpdatePR(number int, title, body string) (*PullRequest, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/pulls/%d", c.BaseURL, c.Repo, number)
	payload := map[string]any{
		"title": title,
		"body":  body,
	}
	var pr PullRequest
	if err := c.doJSON(http.MethodPatch, endpoint, payload, &pr); err != nil {
		return nil, err
	}
	return &pr, nil
}

// ClosePR closes a pull request and optionally posts a closing comment first.
func (c *Client) ClosePR(number int, comment string) error {
	if comment != "" {
		commentURL := fmt.Sprintf("%s/repos/%s/issues/%d/comments", c.BaseURL, c.Repo, number)
		_ = c.doJSON(http.MethodPost, commentURL, map[string]any{"body": comment}, nil)
	}
	endpoint := fmt.Sprintf("%s/repos/%s/pulls/%d", c.BaseURL, c.Repo, number)
	return c.doJSON(http.MethodPatch, endpoint, map[string]any{"state": "closed"}, nil)
}

func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if req.Method == http.MethodPost || req.Method == http.MethodPatch {
		req.Header.Set("Content-Type", "application/json")
	}
}

func (c *Client) doJSON(method, endpoint string, in any, out any) error {
	var bodyReader io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, endpoint, bodyReader)
	if err != nil {
		return err
	}
	c.setHeaders(req)
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("github %s %s returned %d: %s", method, endpoint, resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	if out != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return err
		}
	}
	return nil
}
