package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/diegolanda/learnpath/internal/app"
)

const (
	defaultGHBinary = "gh"
	ghKillGrace     = time.Second
	authCheckTime   = 10 * time.Second
)

type GHClient struct {
	Binary string
}

func (c GHClient) Name() string {
	return "gh CLI"
}

func (c GHClient) Get(ctx context.Context, path string) ([]byte, error) {
	stdout, stderr, err := c.run(ctx, "api", "--method", "GET", "-H", "Accept: application/vnd.github+json", path)
	if err == nil {
		if len(stdout) > maxResponseSize {
			return nil, errTooLarge
		}
		return stdout, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return nil, fmt.Errorf("%w: run gh: %v", app.ErrGitHubUnreachable, err)
	}
	return nil, ghError(stderr)
}

func (c GHClient) SignedIn(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, authCheckTime)
	defer cancel()
	_, _, err := c.run(ctx, "auth", "status")
	return err == nil
}

func (c GHClient) run(ctx context.Context, args ...string) ([]byte, []byte, error) {
	resolved, err := exec.LookPath(c.binary())
	if err != nil {
		return nil, nil, fmt.Errorf("%w: gh is not installed or not on PATH", app.ErrGitHubUnreachable)
	}
	workdir, err := os.MkdirTemp("", "learnpath-gh-*")
	if err != nil {
		return nil, nil, fmt.Errorf("create an empty working directory: %w", err)
	}
	defer os.RemoveAll(workdir)
	cmd := exec.CommandContext(ctx, resolved, args...)
	cmd.Dir = workdir
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "NO_COLOR=1", "GH_NO_UPDATE_NOTIFIER=1")
	cmd.WaitDelay = ghKillGrace
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &limitWriter{buf: &stdout, limit: maxResponseSize + 1}
	cmd.Stderr = &limitWriter{buf: &stderr, limit: 64 << 10}
	err = cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

func (c GHClient) binary() string {
	if c.Binary == "" {
		return defaultGHBinary
	}
	return c.Binary
}

var ghStatus = regexp.MustCompile(`\(HTTP (\d{3})\)`)

func ghError(stderr []byte) error {
	text := string(stderr)
	match := ghStatus.FindStringSubmatch(text)
	if match == nil {
		return fmt.Errorf("%w: gh: %s", app.ErrGitHubUnreachable, firstLine(text))
	}
	code, _ := strconv.Atoi(match[1])
	return statusError(code, strings.Contains(strings.ToLower(text), "rate limit"))
}

type limitWriter struct {
	buf   *bytes.Buffer
	limit int
}

func (w *limitWriter) Write(p []byte) (int, error) {
	room := w.limit - w.buf.Len()
	if room > 0 {
		w.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if len(line) > 200 {
		return line[:200]
	}
	return line
}

func Choose(ctx context.Context, gh GHClient) Client {
	if gh.SignedIn(ctx) {
		return gh
	}
	return NewRESTClient()
}
