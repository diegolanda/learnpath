package web

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

const maxUploadBytes = 21 << 20

var errNoUpload = errors.New("choose the export ZIP file first")

var errImportExpired = errors.New("this import is no longer open. Import again")

const keepStyle = "keep"

type importView struct {
	Username     string
	Via          string
	DemoLinkedIn bool
	DemoResume   bool
	Pending      *proposalView
}

type proposalView struct {
	Token    string
	Title    string
	Meta     string
	Empty    string
	Warnings []string
	Rows     []proposalRow
	Style    *styleView
	Levels   []levelOption
}

type proposalRow struct {
	ID       skills.ID
	Name     string
	Level    int
	Years    float64
	Current  int
	Checked  bool
	Sources  []string
	Notes    []string
	Conflict string
}

type styleView struct {
	LearnsBy   string
	TestsFirst bool
	SmallSteps bool
	Summary    string
}

var sourceLabels = map[evidence.Source]string{
	evidence.SourceGitHub:   "GitHub",
	evidence.SourceAgent:    "Agent",
	evidence.SourceLinkedIn: "LinkedIn",
	evidence.SourceResume:   "Resume",
}

var modeLabels = map[profile.LearningMode]string{
	profile.LearnByBuilding: "Learns by building projects",
	profile.LearnByReading:  "Learns from docs and courses",
	profile.LearnByExample:  "Learns by changing existing code",
}

func (s *Server) importGitHubForm(w http.ResponseWriter, r *http.Request) {
	err := parseForm(w, r)
	var imported app.Import
	if err == nil {
		imported, err = s.app.ImportGitHub(r.Context(), r.PostFormValue("username"))
	}
	if err == nil {
		s.record(imported.Outcome)
		s.holdImport(imported)
	}
	s.respond(w, r, noticeView{}, nil, err)
}

func (s *Server) acceptImportForm(w http.ResponseWriter, r *http.Request) {
	accepted, err := s.acceptedFromForm(w, r)
	if err == nil {
		_, err = s.app.AcceptImport(r.Context(), s.profileID, accepted)
	}
	notice := noticeView{}
	if err == nil {
		s.dropImport()
		notice.Text = savedText(accepted)
	}
	s.respond(w, r, notice, nil, err)
}

func (s *Server) cancelImport(w http.ResponseWriter, r *http.Request) {
	s.dropImport()
	s.respond(w, r, noticeView{}, nil, nil)
}

func (s *Server) acceptedFromForm(w http.ResponseWriter, r *http.Request) (app.Accepted, error) {
	if err := parseForm(w, r); err != nil {
		return app.Accepted{}, err
	}
	pending, token := s.pendingImportWithToken()
	if pending == nil || r.PostFormValue("import") != token {
		return app.Accepted{}, errImportExpired
	}
	var accepted app.Accepted
	for _, raw := range r.PostForm["accept"] {
		skill, err := skillRowFromForm(r, raw)
		if err != nil {
			return app.Accepted{}, err
		}
		if _, ok := pending.Proposal.For(skill.ID); !ok {
			return app.Accepted{}, fmt.Errorf("skill %d is not in this import: %w", skill.ID, errBadForm)
		}
		accepted.Skills = append(accepted.Skills, skill)
	}
	if r.PostFormValue("style") == keepStyle {
		accepted.Style = pending.Style
	}
	return accepted, nil
}

func skillRowFromForm(r *http.Request, raw string) (profile.Skill, error) {
	id, err := strconv.Atoi(raw)
	if err != nil {
		return profile.Skill{}, fmt.Errorf("skill %q: %w", raw, errBadForm)
	}
	level, err := strconv.Atoi(r.PostFormValue("level-" + raw))
	if err != nil {
		return profile.Skill{}, fmt.Errorf("level for skill %d: %w", id, errBadForm)
	}
	years := 0.0
	if text := strings.TrimSpace(r.PostFormValue("years-" + raw)); text != "" {
		if years, err = strconv.ParseFloat(text, 64); err != nil {
			return profile.Skill{}, fmt.Errorf("years for skill %d: %w", id, errBadForm)
		}
	}
	return profile.Skill{ID: skills.ID(id), Level: profile.Level(level), Years: years}, nil
}

func savedText(accepted app.Accepted) string {
	kept := 0
	for _, skill := range accepted.Skills {
		if skill.Level != profile.LevelNone {
			kept++
		}
	}
	text := fmt.Sprintf("Saved %d skill%s from the import", kept, plural(kept))
	if !accepted.Style.IsZero() {
		text += " and your working style"
	}
	return text + "."
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (s *Server) holdImport(imported app.Import) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.imported = &imported
	s.importSeq++
}

func (s *Server) dropImport() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.imported = nil
}

func (s *Server) pendingImportWithToken() (*app.Import, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.imported, strconv.FormatUint(s.importSeq, 10)
}

func (s *Server) importView(p profile.Profile) importView {
	v := importView{Username: s.githubUser, Via: s.githubVia, DemoLinkedIn: len(s.demoLinkedIn) > 0, DemoResume: s.demoResume != ""}
	pending, token := s.pendingImportWithToken()
	if pending == nil {
		return v
	}
	if pending.Origin == evidence.SourceGitHub {
		v.Username = pending.Username
	}
	title, meta := proposalHeading(*pending)
	empty := map[evidence.Source]string{
		evidence.SourceGitHub:   "No catalog skill was found in these repos.",
		evidence.SourceLinkedIn: "No catalog skill was found in this export.",
		evidence.SourceResume:   "No catalog skill was found in this resume.",
	}[pending.Origin]
	v.Pending = &proposalView{
		Token:    token,
		Title:    title,
		Meta:     meta,
		Empty:    empty,
		Warnings: append(slices.Clone(pending.GitHubWarnings), pending.Outcome.Warnings...),
		Rows:     s.proposalRows(pending.Proposal, p),
		Style:    styleOf(pending.Style),
		Levels:   levelOptions()[1:],
	}
	return v
}

func proposalHeading(imported app.Import) (string, string) {
	if imported.Origin == evidence.SourceLinkedIn {
		return "Import from your LinkedIn export", fmt.Sprintf("%d position%s read · levels from the export", imported.Positions, plural(imported.Positions))
	}
	how := "assessed by " + imported.Source
	if imported.Degraded {
		how = "levels from rules"
	}
	if imported.Origin == evidence.SourceResume {
		if imported.Degraded {
			how = "skill names only, no agent levels"
		}
		return "Import from your resume", "read once, not kept · " + how
	}
	return "Import from GitHub · " + imported.Username, fmt.Sprintf("%d repo%s read · %s", imported.Repos, plural(imported.Repos), how)
}

func (s *Server) importLinkedInForm(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	err := r.ParseMultipartForm(maxUploadBytes)
	if err != nil {
		err = bodyError(err)
	}
	if errors.Is(err, errTooLarge) {
		err = fmt.Errorf("upload: %w", app.ErrExportTooLarge)
	}
	var imported app.Import
	if err == nil {
		imported, err = s.importUpload(r)
	}
	if err == nil {
		s.holdImport(imported)
	}
	s.respond(w, r, noticeView{}, nil, err)
}

func (s *Server) importUpload(r *http.Request) (app.Import, error) {
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("export")
	if err != nil {
		return app.Import{}, fmt.Errorf("export file: %w", errNoUpload)
	}
	defer file.Close()
	return s.app.ImportLinkedIn(r.Context(), file, header.Size)
}

func (s *Server) importDemoLinkedIn(w http.ResponseWriter, r *http.Request) {
	if len(s.demoLinkedIn) == 0 {
		http.NotFound(w, r)
		return
	}
	imported, err := s.app.ImportLinkedIn(r.Context(), bytes.NewReader(s.demoLinkedIn), int64(len(s.demoLinkedIn)))
	if err == nil {
		s.holdImport(imported)
	}
	s.respond(w, r, noticeView{}, nil, err)
}

func (s *Server) proposalRows(proposal evidence.Proposal, p profile.Profile) []proposalRow {
	rows := make([]proposalRow, 0, len(proposal.Suggestions))
	for _, sg := range proposal.Suggestions {
		row := proposalRow{ID: sg.SkillID, Name: s.name(sg.SkillID), Level: int(sg.Level), Years: math.Round(sg.Years*2) / 2, Current: int(p.LevelOf(sg.SkillID))}
		for _, src := range sg.Sources {
			row.Sources = append(row.Sources, sourceLabels[src])
		}
		for _, item := range sg.Evidence {
			if item.Note != "" {
				row.Notes = append(row.Notes, sourceLabels[item.Source]+": "+item.Note)
			}
		}
		row.Checked = row.Current < row.Level
		row.Conflict = conflictText(sg)
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b proposalRow) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return rows
}

func conflictText(sg evidence.Suggestion) string {
	var parts []string
	for _, c := range sg.Conflicts {
		var claims []string
		for _, item := range c.Claims {
			if c.Field == evidence.ConflictLevel {
				claims = append(claims, fmt.Sprintf("%s says level %d", sourceLabels[item.Source], item.Level))
			} else {
				claims = append(claims, fmt.Sprintf("%s says %g years", sourceLabels[item.Source], item.Years))
			}
		}
		parts = append(parts, strings.Join(claims, ", ")+".")
	}
	if len(parts) == 0 {
		return ""
	}
	return "Sources disagree. " + strings.Join(parts, " ") + " Check the value before you save."
}

func styleOf(style profile.WorkingStyle) *styleView {
	if style.IsZero() {
		return nil
	}
	return &styleView{LearnsBy: modeLabels[style.LearnsBy], TestsFirst: style.TestsFirst, SmallSteps: style.SmallSteps, Summary: style.Summary}
}
