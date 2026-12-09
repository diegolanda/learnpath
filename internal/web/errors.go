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
}

var conflicts = []error{app.ErrNotInPath, app.ErrStepDone, app.ErrStepChanged}

func statusFor(err error) int {
	switch {
	case errors.Is(err, errTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, errNotJSON):
		return http.StatusUnsupportedMediaType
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
	if statusFor(err) == http.StatusInternalServerError {
		return "Something went wrong on the server. Try again."
	}
	return err.Error()
}
