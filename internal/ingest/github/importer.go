package github

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/skills"
)

const (
	maxRepos       = 10
	commitsPerRepo = 30
	listPageSize   = 50
	parallelReads  = 4
	importTimeout  = 90 * time.Second
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)

type Options struct {
	Private bool
}

type Importer struct {
	client  Client
	catalog catalogMap
	private bool
}

func NewImporter(client Client, graph *skills.Graph, opts Options) (*Importer, error) {
	catalog, err := newCatalogMap(graph)
	if err != nil {
		return nil, err
	}
	return &Importer{client: client, catalog: catalog, private: opts.Private}, nil
}

func (im *Importer) Fetch(ctx context.Context, username string) (app.Signals, error) {
	if !usernamePattern.MatchString(username) {
		return app.Signals{}, fmt.Errorf("%q: %w", username, app.ErrInvalidGitHubUsername)
	}
	ctx, cancel := context.WithTimeout(ctx, importTimeout)
	defer cancel()
	repos, warnings, err := im.listRepos(ctx, username)
	if err != nil {
		return app.Signals{}, fmt.Errorf("import %s from GitHub: %w", username, err)
	}
	reports, err := im.readRepos(ctx, username, repos)
	if err != nil {
		return app.Signals{}, fmt.Errorf("import %s from GitHub: %w", username, err)
	}
	return im.signals(reports, warnings), nil
}

func (im *Importer) listRepos(ctx context.Context, username string) ([]repo, []string, error) {
	listPath := fmt.Sprintf("/users/%s/repos?type=owner&sort=pushed&per_page=%d", username, listPageSize)
	var warnings []string
	own := false
	if im.private {
		var err error
		own, err = im.signedInAs(ctx, username)
		if err != nil {
			return nil, nil, err
		}
		if own {
			listPath = fmt.Sprintf("/user/repos?affiliation=owner&sort=pushed&per_page=%d", listPageSize)
		} else {
			warnings = append(warnings, "Only public repos were read: private repos need the gh CLI, signed in as this user.")
		}
	}
	var list []repo
	if err := im.getJSON(ctx, listPath, &list); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, nil, fmt.Errorf("%s: %w", username, app.ErrGitHubUserNotFound)
		}
		return nil, nil, fmt.Errorf("list repos: %w", listError(err))
	}
	return pick(list, own), warnings, nil
}

func (im *Importer) signedInAs(ctx context.Context, username string) (bool, error) {
	var me user
	err := im.getJSON(ctx, "/user", &me)
	switch {
	case err == nil:
		return strings.EqualFold(me.Login, username), nil
	case fatal(err):
		return false, err
	default:
		return false, nil
	}
}

func pick(list []repo, ownList bool) []repo {
	kept := slices.DeleteFunc(slices.Clone(list), func(r repo) bool {
		return r.Fork || (r.Private && !ownList)
	})
	slices.SortStableFunc(kept, func(a, b repo) int {
		return cmp.Or(b.PushedAt.Compare(a.PushedAt), strings.Compare(a.Name, b.Name))
	})
	return kept[:min(len(kept), maxRepos)]
}

type repoReport struct {
	repo      repo
	languages map[string]int
	files     []string
	commits   []commit
	npm       []string
	python    []string
	warnings  []string
	read      bool
	err       error
}

func (im *Importer) readRepos(ctx context.Context, username string, repos []repo) ([]repoReport, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reports := make([]repoReport, len(repos))
	slots := make(chan struct{}, parallelReads)
	var wg sync.WaitGroup
	var once sync.Once
	var firstErr error
	for i, r := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			reports[i] = im.readRepo(ctx, username, r)
			if reports[i].err != nil {
				once.Do(func() {
					firstErr = reports[i].err
					cancel()
				})
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return reports, nil
}

func (im *Importer) readRepo(ctx context.Context, username string, r repo) repoReport {
	report := repoReport{repo: r}
	base := "/repos/" + url.PathEscape(r.Owner.Login) + "/" + url.PathEscape(r.Name)
	if !report.fetch(ctx, im, base+"/languages", &report.languages, "languages") {
		return report
	}
	var files tree
	treePath := base + "/git/trees/" + escapeSegments(r.DefaultBranch) + "?recursive=1"
	if r.DefaultBranch == "" || !report.fetch(ctx, im, treePath, &files, "file tree") {
		return report
	}
	report.read = true
	report.files = files.files()
	if files.Truncated {
		report.warn("the file tree is too large, so part of it was not read")
	}
	commitsPath := fmt.Sprintf("%s/commits?author=%s&per_page=%d", base, url.QueryEscape(username), commitsPerRepo)
	if !report.fetch(ctx, im, commitsPath, &report.commits, "commits") {
		return report
	}
	if slices.Contains(report.files, "package.json") {
		if text, ok := report.readFile(ctx, im, base, "package.json"); ok {
			var deps packageJSON
			if err := decodeInto([]byte(text), &deps); err != nil {
				report.warn("package.json could not be read")
			} else {
				report.npm = deps.names()
			}
		}
	}
	if slices.Contains(report.files, "requirements.txt") {
		if text, ok := report.readFile(ctx, im, base, "requirements.txt"); ok {
			report.python = requirementNames(text)
		}
	}
	return report
}

func (rep *repoReport) fetch(ctx context.Context, im *Importer, apiPath string, into any, what string) bool {
	err := im.getJSON(ctx, apiPath, into)
	switch {
	case err == nil:
		return true
	case fatal(err):
		rep.err = err
	case errors.Is(err, errEmptyRepo):
		rep.warn("the repo is empty")
	default:
		rep.warn(fmt.Sprintf("%s could not be read (%v)", what, err))
	}
	return false
}

func (rep *repoReport) readFile(ctx context.Context, im *Importer, base, name string) (string, bool) {
	var content fileContent
	if !rep.fetch(ctx, im, base+"/contents/"+name, &content, name) {
		return "", false
	}
	text, err := content.text()
	if err != nil {
		rep.warn(name + " could not be decoded")
		return "", false
	}
	return text, true
}

func (rep *repoReport) warn(text string) {
	rep.warnings = append(rep.warnings, rep.repo.Name+": "+text+".")
}

func (im *Importer) getJSON(ctx context.Context, apiPath string, into any) error {
	body, err := im.client.Get(ctx, apiPath)
	if err != nil {
		return err
	}
	if err := decodeInto(body, into); err != nil {
		return fmt.Errorf("%s: %w", apiPath, err)
	}
	return nil
}

func listError(err error) error {
	switch {
	case fatal(err), errors.Is(err, app.ErrGitHubRefused):
		return err
	case errors.Is(err, errUnauthorized):
		return fmt.Errorf("%w: %v", app.ErrGitHubRefused, err)
	default:
		return fmt.Errorf("%w: %v", app.ErrGitHubUnreachable, err)
	}
}

func escapeSegments(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}
