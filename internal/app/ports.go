package app

import (
	"context"
	"errors"
	"io"

	"github.com/diegolanda/learnpath/internal/profile"
)

var ErrProfileNotFound = errors.New("profile not found")

var (
	ErrInvalidGitHubUsername = errors.New("GitHub username is not valid")
	ErrGitHubUserNotFound    = errors.New("GitHub user not found")
	ErrGitHubUnreachable     = errors.New("GitHub cannot be reached")
	ErrGitHubRateLimited     = errors.New("GitHub rate limit reached")
	ErrGitHubRefused         = errors.New("GitHub refused the request")

	ErrNotLinkedInExport = errors.New("the file is not a LinkedIn data export ZIP")
	ErrExportHasNoSkills = errors.New("the export has no Skills.csv")
	ErrExportTooLarge    = errors.New("the export is larger than the limit")

	ErrResumeEmpty    = errors.New("the resume is empty")
	ErrResumeNotText  = errors.New("the resume is not UTF-8 text")
	ErrResumeTooLarge = errors.New("the resume is larger than the limit")
)

type Store interface {
	Load(ctx context.Context, id string) (profile.Profile, error)
	Save(ctx context.Context, p profile.Profile) error
	Update(ctx context.Context, id string, change func(profile.Profile) (profile.Profile, error)) (profile.Profile, error)
	Delete(ctx context.Context, id string) error
}

type GitHubSource interface {
	Fetch(ctx context.Context, username string) (Signals, error)
}

type LinkedInSource interface {
	Read(ctx context.Context, archive io.ReaderAt, size int64) (Signals, error)
}

type ResumeSource interface {
	Read(ctx context.Context, text string) (Signals, error)
}

type Sources struct {
	GitHub   GitHubSource
	LinkedIn LinkedInSource
	Resume   ResumeSource
}
