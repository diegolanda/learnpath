package web

import (
	"errors"
	"net/http"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/profile"
)

var (
	errBadForm      = errors.New("the request is not valid")
	errUnknownName  = errors.New("no skill in the catalog has that name")
	errBadSkillPath = errors.New("the skill id in the address is not a number")
	errTooLarge     = errors.New("the request is too large")
	errNotJSON      = errors.New("the request body must be application/json")
	errNotLocal     = errors.New("the request is not for this computer")
	errCrossSite    = errors.New("the request comes from another site")
)

var badInput = []error{
	errBadForm,
	errUnknownName,
	errBadSkillPath,
	app.ErrUnknownSkill,
	profile.ErrLevelOutOfRange,
	profile.ErrInvalidYears,
	profile.ErrUnknownGoalKind,
	profile.ErrEmptyGoal,
	profile.ErrDuplicateTarget,
	profile.ErrInvalidTarget,
	profile.ErrDuplicateSkill,
	profile.ErrInvalidStyle,
}

type knownFailure struct {
	err     error
	code    int
	message string
}

var githubFailures = []knownFailure{
	{app.ErrInvalidGitHubUsername, http.StatusBadRequest, "That is not a GitHub username. Use letters, digits and hyphens, up to 39 characters."},
	{app.ErrGitHubUserNotFound, http.StatusNotFound, "No GitHub user has that name. Check the spelling and try again."},
	{app.ErrGitHubRateLimited, http.StatusTooManyRequests, "GitHub's limit for calls without a login is used up. Try again in an hour, or run gh auth login and restart learnpath."},
	{app.ErrGitHubRefused, http.StatusBadGateway, "GitHub refused the request. Private repos need gh signed in as that user."},
	{app.ErrGitHubUnreachable, http.StatusBadGateway, "GitHub cannot be reached. Check your connection and try again. Your profile did not change."},
	{app.ErrGitHubOff, http.StatusServiceUnavailable, "GitHub import is not set up on this server."},
	{app.ErrExportHasNoSkills, http.StatusBadRequest, "This ZIP has no Skills.csv. Upload the full data export that LinkedIn emails you (Settings, Data privacy, Get a copy of your data)."},
	{app.ErrNotLinkedInExport, http.StatusBadRequest, "This file is not a LinkedIn data export ZIP. Upload the ZIP that LinkedIn emails you."},
	{app.ErrExportTooLarge, http.StatusRequestEntityTooLarge, "This export is too large. learnpath reads exports up to 20 MB, with at most 500 files and CSV files up to 4 MB."},
	{app.ErrLinkedInOff, http.StatusServiceUnavailable, "LinkedIn import is not set up on this server."},
	{app.ErrResumeEmpty, http.StatusBadRequest, "Paste your resume text or choose a .txt or .md file first."},
	{app.ErrResumeNotText, http.StatusBadRequest, "This file is not UTF-8 text. Save your resume as UTF-8 .txt or .md, or paste its text."},
	{app.ErrResumeTooLarge, http.StatusRequestEntityTooLarge, "This resume is too large. learnpath reads resumes up to 200 KB of text."},
	{app.ErrResumeOff, http.StatusServiceUnavailable, "Resume import is not set up on this server."},
	{errNoUpload, http.StatusBadRequest, "Choose the export ZIP file first."},
}

var conflicts = []error{app.ErrNotInPath, app.ErrStepDone, errImportExpired}

func statusFor(err error) int {
	switch {
	case errors.Is(err, errTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, errNotJSON):
		return http.StatusUnsupportedMediaType
	}
	for _, f := range githubFailures {
		if errors.Is(err, f.err) {
			return f.code
		}
	}
	for _, target := range badInput {
		if errors.Is(err, target) {
			return http.StatusBadRequest
		}
	}
	for _, target := range conflicts {
		if errors.Is(err, target) {
			return http.StatusConflict
		}
	}
	return http.StatusInternalServerError
}

func messageFor(err error) string {
	for _, f := range githubFailures {
		if errors.Is(err, f.err) {
			return f.message
		}
	}
	if statusFor(err) == http.StatusInternalServerError {
		return "Something went wrong on the server. Try again."
	}
	return err.Error()
}
