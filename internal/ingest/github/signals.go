package github

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

const (
	mainLanguageShare = 0.1
	reposForShipped   = 3
	namedRepos        = 3
	sampledSubjects   = 10
	subjectLength     = 72
	hoursPerYear      = 24 * 365.25
	rateWindowWeeks   = 12
	hoursPerWeek      = 24 * 7
)

var conventionalCommit = regexp.MustCompile(`^[a-z]+(\([^)]*\))?!?: `)

type usage struct {
	repos       []string
	first, last time.Time
}

func (im *Importer) signals(all []repoReport, warnings []string) app.Signals {
	var reports []repoReport
	for _, rep := range all {
		warnings = append(warnings, rep.warnings...)
		if rep.read {
			reports = append(reports, rep)
		}
	}
	uses := map[skills.ID]*usage{}
	var tests, code int
	var commits []commit
	for _, rep := range reports {
		for _, id := range im.repoSkills(rep) {
			use(uses, id, rep.repo)
		}
		for _, f := range rep.files {
			if skipped(f) || !isCodeFile(f) {
				continue
			}
			code++
			if isTestFile(f) {
				tests++
			}
		}
		commits = append(commits, rep.commits...)
	}
	return app.Signals{
		Items:          im.items(uses, len(reports)),
		Repos:          len(reports),
		TestFileRatio:  ratio(tests, code),
		CommitsPerWeek: commitRate(commits),
		Notes:          im.notes(reports, commits, tests, code),
		Warnings:       warnings,
	}
}

func (im *Importer) repoSkills(rep repoReport) []skills.ID {
	var ids []skills.ID
	total := 0
	for _, size := range rep.languages {
		total += size
	}
	primary := mainLanguage(rep.languages)
	for lang, size := range rep.languages {
		id, ok := im.catalog.language[lang]
		if ok && (lang == primary || float64(size) >= mainLanguageShare*float64(total)) {
			ids = append(ids, id)
		}
	}
	ids = append(ids, im.catalog.filesToSkills(rep.files)...)
	ids = append(ids, lookup(im.catalog.npm, rep.npm)...)
	ids = append(ids, lookup(im.catalog.python, rep.python)...)
	slices.Sort(ids)
	return slices.Compact(ids)
}

func lookup(table map[string]skills.ID, names []string) []skills.ID {
	var ids []skills.ID
	for _, name := range names {
		if id, ok := table[name]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func use(uses map[skills.ID]*usage, id skills.ID, r repo) {
	u, ok := uses[id]
	if !ok {
		u = &usage{first: r.CreatedAt, last: r.PushedAt}
		uses[id] = u
	}
	u.repos = append(u.repos, r.Name)
	if r.CreatedAt.Before(u.first) {
		u.first = r.CreatedAt
	}
	if r.PushedAt.After(u.last) {
		u.last = r.PushedAt
	}
}

func (im *Importer) items(uses map[skills.ID]*usage, total int) []evidence.Item {
	items := make([]evidence.Item, 0, len(uses))
	for _, id := range slices.Sorted(maps.Keys(uses)) {
		u := uses[id]
		level := profile.LevelGuided
		if len(u.repos) >= reposForShipped {
			level = profile.LevelIndependent
		}
		items = append(items, evidence.Item{
			Source:  evidence.SourceGitHub,
			SkillID: id,
			Level:   level,
			Years:   halfYears(u.last.Sub(u.first)),
			Note:    fmt.Sprintf("Used in %d of %d %s: %s", len(u.repos), total, im.repoWord(), nameList(u.repos)),
		})
	}
	return items
}

func (im *Importer) repoWord() string {
	if im.private {
		return "repos read"
	}
	return "public repos"
}

func nameList(names []string) string {
	shown := strings.Join(names[:min(len(names), namedRepos)], ", ")
	if len(names) > namedRepos {
		shown += fmt.Sprintf(" and %d more", len(names)-namedRepos)
	}
	return shown
}

func halfYears(d time.Duration) float64 {
	if d <= 0 {
		return 0
	}
	return math.Floor(d.Hours()/hoursPerYear*2) / 2
}

func ratio(part, whole int) float64 {
	if whole == 0 {
		return 0
	}
	return math.Round(float64(part)/float64(whole)*100) / 100
}

func commitRate(commits []commit) float64 {
	if len(commits) == 0 {
		return 0
	}
	latest := commits[0].Commit.Committer.Date
	for _, c := range commits {
		if c.Commit.Committer.Date.After(latest) {
			latest = c.Commit.Committer.Date
		}
	}
	since := latest.Add(-rateWindowWeeks * hoursPerWeek * time.Hour)
	recent := 0
	for _, c := range commits {
		if c.Commit.Committer.Date.After(since) {
			recent++
		}
	}
	return math.Round(float64(recent)/rateWindowWeeks*10) / 10
}

func mainLanguage(languages map[string]int) string {
	primary, most := "", -1
	for _, lang := range slices.Sorted(maps.Keys(languages)) {
		if languages[lang] > most {
			primary, most = lang, languages[lang]
		}
	}
	return primary
}

func (im *Importer) notes(reports []repoReport, commits []commit, tests, code int) []string {
	var repos []string
	for _, rep := range reports {
		entry := rep.repo.Name
		if lang := mainLanguage(rep.languages); lang != "" {
			entry += " (" + lang + ")"
		}
		repos = append(repos, entry)
	}
	notes := []string{fmt.Sprintf("Read %d %s, newest push first: %s.", len(reports), im.repoWord(), strings.Join(repos, ", "))}
	notes = append(notes, fmt.Sprintf("Test files: %d of %d code files.", tests, code))
	if len(commits) == 0 {
		return notes
	}
	return append(notes, commitStyle(commits), recentSubjects(commits))
}

func commitStyle(commits []commit) string {
	var conventional, withBody, length int
	for _, c := range commits {
		subject, body, _ := strings.Cut(strings.TrimSpace(c.Commit.Message), "\n")
		length += len([]rune(subject))
		if conventionalCommit.MatchString(subject) {
			conventional++
		}
		if strings.TrimSpace(body) != "" {
			withBody++
		}
	}
	n := len(commits)
	return fmt.Sprintf("Commit messages: %d read, %d%% use Conventional Commits, %d%% have a body, subjects average %d characters.",
		n, conventional*100/n, withBody*100/n, length/n)
}

func recentSubjects(commits []commit) string {
	sorted := slices.Clone(commits)
	slices.SortStableFunc(sorted, func(a, b commit) int {
		return cmp.Compare(b.Commit.Committer.Date.Unix(), a.Commit.Committer.Date.Unix())
	})
	var subjects []string
	for _, c := range sorted[:min(len(sorted), sampledSubjects)] {
		subject, _, _ := strings.Cut(strings.TrimSpace(c.Commit.Message), "\n")
		if runes := []rune(subject); len(runes) > subjectLength {
			subject = string(runes[:subjectLength])
		}
		subjects = append(subjects, fmt.Sprintf("%q", subject))
	}
	return "Recent commit subjects: " + strings.Join(subjects, ", ") + "."
}
