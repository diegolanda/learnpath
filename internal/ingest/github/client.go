package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/diegolanda/learnpath/internal/app"
)

const maxResponseSize = 8 << 20

var (
	errNotFound     = errors.New("not found on GitHub")
	errEmptyRepo    = errors.New("repository is empty")
	errUnauthorized = errors.New("not signed in to GitHub")
	errForbidden    = app.ErrGitHubRefused
	errTooLarge     = errors.New("GitHub answer is larger than the limit")
)

type Client interface {
	Name() string
	Get(ctx context.Context, path string) ([]byte, error)
}

func statusError(code int, rateLimited bool) error {
	switch {
	case code == http.StatusNotFound:
		return errNotFound
	case code == http.StatusConflict:
		return errEmptyRepo
	case code == http.StatusUnauthorized:
		return errUnauthorized
	case code == http.StatusTooManyRequests, code == http.StatusForbidden && rateLimited:
		return app.ErrGitHubRateLimited
	case code == http.StatusForbidden:
		return errForbidden
	case code >= http.StatusInternalServerError:
		return fmt.Errorf("%w: HTTP %d", app.ErrGitHubUnreachable, code)
	default:
		return fmt.Errorf("%w: unexpected HTTP %d", errForbidden, code)
	}
}

func fatal(err error) bool {
	return errors.Is(err, app.ErrGitHubUnreachable) || errors.Is(err, app.ErrGitHubRateLimited) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
