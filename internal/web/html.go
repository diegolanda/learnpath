package web

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

const maxFormBytes = 64 << 10

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, r, noticeView{}, nil, http.StatusOK)
}

func (s *Server) renderPage(w http.ResponseWriter, r *http.Request, notice noticeView, change *changeView, code int) {
	b, err := s.board(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	b.Notice, b.Change = notice, change
	s.write(w, r, code, "page", pageView{Label: s.profileLabel, Status: s.statusView(false), Board: b})
}

func (s *Server) respond(w http.ResponseWriter, r *http.Request, notice noticeView, change *changeView, err error) {
	code := http.StatusOK
	if err != nil {
		code = statusFor(err)
		notice = noticeView{Error: true, Text: messageFor(err)}
		s.logFailure(r, err, code)
	}
	if !isHTMX(r) {
		if err == nil && change == nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		s.renderPage(w, r, notice, change, code)
		return
	}
	b, boardErr := s.board(r.Context())
	if boardErr != nil {
		s.fail(w, r, boardErr)
		return
	}
	b.Notice, b.Change = notice, change
	s.write(w, r, code, "board-update", struct {
		Board  boardView
		Status statusView
	}{b, s.statusView(true)})
}

func (s *Server) write(w http.ResponseWriter, r *http.Request, code int, name string, data any) {
	var buf bytes.Buffer
	if err := s.pages.ExecuteTemplate(&buf, name, data); err != nil {
		s.log.ErrorContext(r.Context(), "render template", "template", name, "err", err)
		http.Error(w, "Something went wrong on the server. Try again.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = buf.WriteTo(w)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	code := statusFor(err)
	s.logFailure(r, err, code)
	if !isHTMX(r) {
		http.Error(w, messageFor(err), code)
		return
	}
	w.Header().Set("HX-Retarget", "#notice")
	w.Header().Set("HX-Reswap", "outerHTML")
	s.write(w, r, code, "notice", noticeView{Error: true, Text: messageFor(err)})
}

func bodyError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return errTooLarge
	}
	return fmt.Errorf("%w: %v", errBadForm, err)
}

func (s *Server) logFailure(r *http.Request, err error, code int) {
	level := s.log.WarnContext
	if code >= http.StatusInternalServerError {
		level = s.log.ErrorContext
	}
	level(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "status", code, "err", err)
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func parseForm(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		return bodyError(err)
	}
	return nil
}

func (s *Server) skillByName(name string) (skills.ID, error) {
	sk, ok := s.graph.FindByName(strings.TrimSpace(name))
	if !ok {
		return 0, fmt.Errorf("%q: %w", strings.TrimSpace(name), errUnknownName)
	}
	return sk.ID, nil
}

func skillFromPath(r *http.Request) (skills.ID, error) {
	n, err := strconv.Atoi(r.PathValue("skill"))
	if err != nil {
		return 0, errBadSkillPath
	}
	return skills.ID(n), nil
}

func (s *Server) setSkillForm(w http.ResponseWriter, r *http.Request) {
	skill, err := s.skillFromForm(w, r)
	if err == nil {
		_, err = s.app.SetSkill(r.Context(), s.profileID, skill)
	}
	s.respond(w, r, noticeView{}, nil, err)
}

func (s *Server) skillFromForm(w http.ResponseWriter, r *http.Request) (profile.Skill, error) {
	if err := parseForm(w, r); err != nil {
		return profile.Skill{}, err
	}
	id, err := s.skillByName(r.PostFormValue("name"))
	if err != nil {
		return profile.Skill{}, err
	}
	level, err := strconv.Atoi(r.PostFormValue("level"))
	if err != nil {
		return profile.Skill{}, fmt.Errorf("level: %w", errBadForm)
	}
	years := 0.0
	if raw := strings.TrimSpace(r.PostFormValue("years")); raw != "" {
		if years, err = strconv.ParseFloat(raw, 64); err != nil {
			return profile.Skill{}, fmt.Errorf("years: %w", errBadForm)
		}
	}
	return profile.Skill{ID: id, Level: profile.Level(level), Years: years}, nil
}

func (s *Server) resolveGoalForm(w http.ResponseWriter, r *http.Request) {
	if err := parseForm(w, r); err != nil {
		s.respond(w, r, noticeView{}, nil, err)
		return
	}
	kind, text := profile.GoalKind(r.PostFormValue("kind")), r.PostFormValue("text")
	current, err := s.app.Profile(r.Context(), s.profileID)
	if err != nil {
		s.respond(w, r, noticeView{}, nil, err)
		return
	}
	if current.Goal.IsZero() {
		set, err := s.app.SetGoal(r.Context(), s.profileID, kind, text)
		if err == nil {
			s.record(set.Proposal.Outcome)
			s.remember(set.Proposal)
		}
		s.respond(w, r, noticeView{}, nil, err)
		return
	}
	change, err := s.app.PreviewGoalChange(r.Context(), s.profileID, kind, text)
	if err != nil {
		s.respond(w, r, noticeView{}, nil, err)
		return
	}
	s.record(change.Proposal.Outcome)
	s.holdPending(goalSummary(change.Goal), change.Proposal)
	s.respond(w, r, noticeView{}, s.changeView(change), nil)
}

func (s *Server) applyGoalForm(w http.ResponseWriter, r *http.Request) {
	goal, err := goalFromForm(w, r)
	if err == nil {
		_, err = s.app.ApplyGoalChange(r.Context(), s.profileID, goal)
	}
	if err == nil {
		s.promotePending(goal)
	}
	s.respond(w, r, noticeView{}, nil, err)
}

func goalFromForm(w http.ResponseWriter, r *http.Request) (profile.Goal, error) {
	if err := parseForm(w, r); err != nil {
		return profile.Goal{}, err
	}
	goal := profile.Goal{Kind: profile.GoalKind(r.PostFormValue("kind")), Text: strings.TrimSpace(r.PostFormValue("text"))}
	for _, raw := range r.PostForm["target"] {
		t, err := parseTarget(raw)
		if err != nil {
			return profile.Goal{}, err
		}
		goal.Targets = append(goal.Targets, t)
	}
	return goal, nil
}

func parseTarget(raw string) (profile.Target, error) {
	idText, levelText, ok := strings.Cut(raw, ":")
	id, idErr := strconv.Atoi(idText)
	level, levelErr := strconv.Atoi(levelText)
	if !ok || idErr != nil || levelErr != nil {
		return profile.Target{}, fmt.Errorf("target %q: %w", raw, errBadForm)
	}
	return profile.Target{SkillID: skills.ID(id), Level: profile.Level(level)}, nil
}

func (s *Server) keepGoal(w http.ResponseWriter, r *http.Request) {
	s.dropPending()
	s.respond(w, r, noticeView{}, nil, nil)
}

func (s *Server) addSkillForm(w http.ResponseWriter, r *http.Request) {
	err := parseForm(w, r)
	var id skills.ID
	if err == nil {
		id, err = s.skillByName(r.PostFormValue("name"))
	}
	if err == nil {
		_, err = s.app.AddSkill(r.Context(), s.profileID, id)
	}
	s.respond(w, r, noticeView{}, nil, err)
}

func (s *Server) removeSkillForm(w http.ResponseWriter, r *http.Request) {
	s.onSkill(w, r, s.app.RemoveSkill)
}

func (s *Server) restoreSkillForm(w http.ResponseWriter, r *http.Request) {
	s.onSkill(w, r, s.app.RestoreSkill)
}

func (s *Server) markDoneForm(w http.ResponseWriter, r *http.Request) {
	s.onSkill(w, r, s.app.MarkDone)
}

func (s *Server) unmarkDoneForm(w http.ResponseWriter, r *http.Request) {
	s.onSkill(w, r, s.app.UnmarkDone)
}

func (s *Server) onSkill(w http.ResponseWriter, r *http.Request, change overrideFunc) {
	id, err := skillFromPath(r)
	if err == nil {
		_, err = change(r.Context(), s.profileID, id)
	}
	s.respond(w, r, noticeView{}, nil, err)
}

func (s *Server) briefFragment(w http.ResponseWriter, r *http.Request) {
	id, err := skillFromPath(r)
	view := briefView{ID: id, Name: s.name(id)}
	var brief app.Brief
	if err == nil {
		brief, err = s.app.StepBrief(r.Context(), s.profileID, id)
	}
	code := http.StatusOK
	if err != nil {
		code = statusFor(err)
		s.logFailure(r, err, code)
		view.Error = messageFor(err)
	} else {
		s.record(brief.Outcome)
		view.Learn, view.Practice, view.DoneWhen = brief.Learn, brief.Practice, brief.DoneWhen
		view.Source, view.Degraded = brief.Source, brief.Degraded
	}
	s.write(w, r, code, "brief-update", struct {
		Brief  briefView
		Status statusView
	}{view, s.statusView(true)})
}

func (s *Server) checkForm(w http.ResponseWriter, r *http.Request) {
	id, err := skillFromPath(r)
	if err == nil {
		err = parseForm(w, r)
	}
	var result app.StepCheck
	if err == nil {
		result, err = s.app.CheckDone(r.Context(), s.profileID, id, r.PostFormValue("evidence"))
	}
	if err == nil {
		s.record(result.Check.Outcome)
	}
	if !isHTMX(r) {
		s.respondPlain(w, r, id, result, err)
		return
	}
	if err == nil && result.Marked {
		w.Header().Set("HX-Retarget", "#board")
		w.Header().Set("HX-Reswap", "outerHTML")
		s.respond(w, r, noticeView{Text: s.name(id) + " is done: " + result.Check.Reason}, nil, nil)
		return
	}
	verdict := verdictView{ID: id}
	code := http.StatusOK
	if err != nil {
		code = statusFor(err)
		s.logFailure(r, err, code)
		verdict.Error = messageFor(err)
	} else {
		c := result.Check
		verdict = verdictView{ID: id, Done: c.Done, Reason: c.Reason, Missing: c.Missing, Source: c.Source, Degraded: c.Degraded}
	}
	s.write(w, r, code, "verdict-update", struct {
		Verdict verdictView
		Status  statusView
	}{verdict, s.statusView(true)})
}

func (s *Server) respondPlain(w http.ResponseWriter, r *http.Request, id skills.ID, result app.StepCheck, err error) {
	if err != nil {
		s.respond(w, r, noticeView{}, nil, err)
		return
	}
	text := s.name(id) + " is not done yet: " + result.Check.Reason
	if result.Marked {
		text = s.name(id) + " is done: " + result.Check.Reason
	}
	s.renderPage(w, r, noticeView{Text: text}, nil, http.StatusOK)
}

func (s *Server) holdPending(goal string, p app.GoalProposal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = &p
	s.pendingGoal = goal
}

func goalSummary(g profile.Goal) string {
	return string(g.Kind) + "\x00" + strings.TrimSpace(g.Text)
}

func (s *Server) dropPending() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = nil
}

func (s *Server) promotePending(goal profile.Goal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending != nil && s.pendingGoal == goalSummary(goal) && samePending(*s.pending, goal) {
		s.proposal = s.pending
	} else {
		s.proposal = nil
	}
	s.pending = nil
}

func samePending(p app.GoalProposal, goal profile.Goal) bool {
	if len(p.Targets) != len(goal.Targets) {
		return false
	}
	for i, t := range p.Targets {
		if t.Target != goal.Targets[i] {
			return false
		}
	}
	return true
}
