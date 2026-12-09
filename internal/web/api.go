package web

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

type skillRequest struct {
	SkillID skills.ID `json:"id"`
}

type goalRequest struct {
	Kind profile.GoalKind `json:"kind"`
	Text string           `json:"text"`
}

type evidenceRequest struct {
	Evidence string `json:"evidence"`
}

type importRequest struct {
	Username string `json:"username"`
}

type apiError struct {
	Error string `json:"error"`
}

func (s *Server) apiRoutes() {
	s.mux.HandleFunc("GET /api/profile", s.apiProfile)
	s.mux.HandleFunc("GET /api/skills", s.apiSkills)
	s.mux.HandleFunc("PUT /api/skills", s.apiSetSkill)
	s.mux.HandleFunc("GET /api/gap", s.apiGap)
	s.mux.HandleFunc("POST /api/gap/add", s.apiOverride(s.app.AddSkill))
	s.mux.HandleFunc("POST /api/gap/remove", s.apiOverride(s.app.RemoveSkill))
	s.mux.HandleFunc("POST /api/gap/restore", s.apiOverride(s.app.RestoreSkill))
	s.mux.HandleFunc("GET /api/path", s.apiPath)
	s.mux.HandleFunc("POST /api/goal", s.apiSetGoal)
	s.mux.HandleFunc("POST /api/goal/preview", s.apiPreviewGoal)
	s.mux.HandleFunc("POST /api/goal/apply", s.apiApplyGoal)
	s.mux.HandleFunc("POST /api/steps/{skill}/done", s.apiStep(s.app.MarkDone))
	s.mux.HandleFunc("POST /api/steps/{skill}/undo", s.apiStep(s.app.UnmarkDone))
	s.mux.HandleFunc("GET /api/steps/{skill}/brief", s.apiBrief)
	s.mux.HandleFunc("POST /api/steps/{skill}/check", s.apiCheck)
	s.mux.HandleFunc("POST /api/import/github", s.apiImportGitHub)
	s.mux.HandleFunc("POST /api/import/accept", s.apiAcceptImport)
}

type overrideFunc = func(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error)

func (s *Server) apiProfile(w http.ResponseWriter, r *http.Request) {
	p, err := s.app.Profile(r.Context(), s.profileID)
	s.reply(w, r, p, err)
}

func (s *Server) apiSkills(w http.ResponseWriter, r *http.Request) {
	s.reply(w, r, s.graph.All(), nil)
}

func (s *Server) apiSetSkill(w http.ResponseWriter, r *http.Request) {
	var skill profile.Skill
	err := decode(w, r, &skill)
	var p profile.Profile
	if err == nil {
		p, err = s.app.SetSkill(r.Context(), s.profileID, skill)
	}
	s.reply(w, r, p, err)
}

func (s *Server) apiGap(w http.ResponseWriter, r *http.Request) {
	items, err := s.app.Gap(r.Context(), s.profileID)
	s.reply(w, r, items, err)
}

func (s *Server) apiOverride(change overrideFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req skillRequest
		err := decode(w, r, &req)
		var p profile.Profile
		if err == nil {
			p, err = change(r.Context(), s.profileID, req.SkillID)
		}
		s.reply(w, r, p, err)
	}
}

func (s *Server) apiPath(w http.ResponseWriter, r *http.Request) {
	plan, err := s.app.Path(r.Context(), s.profileID)
	s.reply(w, r, plan, err)
}

func (s *Server) apiSetGoal(w http.ResponseWriter, r *http.Request) {
	var req goalRequest
	err := decode(w, r, &req)
	var set app.GoalSet
	if err == nil {
		set, err = s.app.SetGoal(r.Context(), s.profileID, req.Kind, req.Text)
	}
	if err == nil {
		s.record(set.Proposal.Outcome)
		s.remember(set.Proposal)
	}
	s.reply(w, r, set, err)
}

func (s *Server) apiPreviewGoal(w http.ResponseWriter, r *http.Request) {
	var req goalRequest
	err := decode(w, r, &req)
	var change app.GoalChange
	if err == nil {
		change, err = s.app.PreviewGoalChange(r.Context(), s.profileID, req.Kind, req.Text)
	}
	if err == nil {
		s.record(change.Proposal.Outcome)
		s.holdPending(goalSummary(change.Goal), change.Proposal)
	}
	s.reply(w, r, change, err)
}

func (s *Server) apiApplyGoal(w http.ResponseWriter, r *http.Request) {
	var goal profile.Goal
	err := decode(w, r, &goal)
	var p profile.Profile
	if err == nil {
		p, err = s.app.ApplyGoalChange(r.Context(), s.profileID, goal)
	}
	if err == nil {
		s.promotePending(goal)
	}
	s.reply(w, r, p, err)
}

func (s *Server) apiStep(change overrideFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := skillFromPath(r)
		var p profile.Profile
		if err == nil {
			p, err = change(r.Context(), s.profileID, id)
		}
		s.reply(w, r, p, err)
	}
}

func (s *Server) apiBrief(w http.ResponseWriter, r *http.Request) {
	id, err := skillFromPath(r)
	var brief app.Brief
	if err == nil {
		brief, err = s.app.StepBrief(r.Context(), s.profileID, id)
	}
	if err == nil {
		s.record(brief.Outcome)
	}
	s.reply(w, r, brief, err)
}

func (s *Server) apiCheck(w http.ResponseWriter, r *http.Request) {
	id, err := skillFromPath(r)
	var req evidenceRequest
	if err == nil {
		err = decode(w, r, &req)
	}
	var check app.DoneCheck
	if err == nil {
		check, err = s.app.CheckDone(r.Context(), s.profileID, id, req.Evidence)
	}
	if err == nil {
		s.record(check.Outcome)
	}
	s.reply(w, r, check, err)
}

func decode(w http.ResponseWriter, r *http.Request, into any) error {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		return errNotJSON
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxFormBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return bodyError(err)
	}
	if dec.More() {
		return fmt.Errorf("%w: more than one JSON value", errBadForm)
	}
	return nil
}

func (s *Server) reply(w http.ResponseWriter, r *http.Request, body any, err error) {
	code := http.StatusOK
	if err != nil {
		code = statusFor(err)
		s.logFailure(r, err, code)
		body = apiError{Error: messageFor(err)}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if encodeErr := json.NewEncoder(w).Encode(body); encodeErr != nil {
		s.log.ErrorContext(r.Context(), "encode response", "err", encodeErr)
	}
}

func (s *Server) apiImportGitHub(w http.ResponseWriter, r *http.Request) {
	var req importRequest
	err := decode(w, r, &req)
	var imported app.Import
	if err == nil {
		imported, err = s.app.ImportGitHub(r.Context(), req.Username)
	}
	if err == nil {
		s.record(imported.Outcome)
	}
	s.reply(w, r, imported, err)
}

func (s *Server) apiAcceptImport(w http.ResponseWriter, r *http.Request) {
	var accepted app.Accepted
	err := decode(w, r, &accepted)
	var p profile.Profile
	if err == nil {
		p, err = s.app.AcceptImport(r.Context(), s.profileID, accepted)
	}
	s.reply(w, r, p, err)
}
