package github

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/diegolanda/learnpath/internal/app"
)

const (
	publicAPI   = "https://api.github.com"
	restTimeout = 20 * time.Second
)

type RESTClient struct {
	BaseURL string
	HTTP    *http.Client
}

func NewRESTClient() RESTClient {
	return RESTClient{BaseURL: publicAPI, HTTP: &http.Client{Timeout: restTimeout}}
}

func (c RESTClient) Name() string {
	return "public API"
}

func (c RESTClient) Get(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(c.BaseURL, "/")+path, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "learnpath")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", app.ErrGitHubUnreachable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		limited := resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != ""
		return nil, statusError(resp.StatusCode, limited)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read answer: %v", app.ErrGitHubUnreachable, err)
	}
	if len(body) > maxResponseSize {
		return nil, errTooLarge
	}
	return body, nil
}

func (c RESTClient) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: restTimeout}
}
