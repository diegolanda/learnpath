package linkedin

import (
	"context"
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
	yearsForIndependent = 3
	monthsPerYear       = 12
)

const earliestYear = 1950

var dateLayouts = []string{"Jan 2006", "January 2006", "2006-01", "2006"}

var genericNames = map[string]bool{
	"design": true, "mobile": true, "automation testing": true, "data analytics": true, "project management": true,
	"ai": true, "api": true, "rag": true, "tailwind": true,
}

var positionColumns = []string{"Title", "Started On", "Finished On"}

type position struct {
	title string
	text  string
	start time.Time
	end   time.Time
}

func readPositions(data []byte, now time.Time) ([]position, []string, error) {
	rows, err := readTable(data, positionColumns...)
	if err != nil {
		return nil, []string{fmt.Sprintf("Positions.csv was not used: %v.", err)}, nil
	}
	var positions []position
	var warnings []string
	for _, row := range rows {
		start, err := parseDate(row["Started On"])
		if err == nil && start.Year() < earliestYear {
			err = fmt.Errorf("year before %d", earliestYear)
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Position %q was skipped: its start date %q is not a month and year.", row["Title"], row["Started On"]))
			continue
		}
		p := position{title: row["Title"], text: row["Title"] + "\n" + row["Description"], start: start, end: now}
		if row["Finished On"] != "" {
			if p.end, err = parseDate(row["Finished On"]); err != nil {
				warnings = append(warnings, fmt.Sprintf("Position %q was skipped: its end date %q is not a month and year.", row["Title"], row["Finished On"]))
				continue
			}
		}
		if p.end.After(now) {
			p.end = now
		}
		if p.end.Before(p.start) {
			warnings = append(warnings, fmt.Sprintf("Position %q was skipped: it ends before it starts, or starts in the future.", row["Title"]))
			continue
		}
		positions = append(positions, p)
	}
	return positions, warnings, nil
}

func parseDate(text string) (time.Time, error) {
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, strings.TrimSpace(text)); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("date %q", text)
}

type matcher []namePattern

type namePattern struct {
	id      skills.ID
	pattern *regexp.Regexp
}

func newMatcher(graph *skills.Graph) matcher {
	var m matcher
	for _, sk := range graph.All() {
		if genericNames[strings.ToLower(sk.Name)] {
			continue
		}
		flags := "(?i)"
		if len(sk.Name) <= 3 {
			flags = ""
		}
		expr := flags + `(^|[^\pL\pN.#+])` + regexp.QuoteMeta(sk.Name) + `($|[^\pL\pN#+])`
		m = append(m, namePattern{id: sk.ID, pattern: regexp.MustCompile(expr)})
	}
	return m
}

func (m matcher) mentions(text string) []skills.ID {
	var ids []skills.ID
	for _, p := range m {
		if p.pattern.MatchString(text) {
			ids = append(ids, p.id)
		}
	}
	return ids
}

type claim struct {
	listed    bool
	positions []position
}

func (rd *Reader) signals(ctx context.Context, listed []string, positions []position, warnings []string) (app.Signals, error) {
	claims := map[skills.ID]*claim{}
	get := func(id skills.ID) *claim {
		if claims[id] == nil {
			claims[id] = &claim{}
		}
		return claims[id]
	}
	for _, name := range listed {
		sk, ok := rd.graph.FindByName(name)
		if !ok {
			continue
		}
		get(sk.ID).listed = true
	}
	for _, p := range positions {
		if err := ctx.Err(); err != nil {
			return app.Signals{}, err
		}
		for _, id := range rd.matcher.mentions(p.text) {
			get(id).positions = append(get(id).positions, p)
		}
	}
	items := make([]evidence.Item, 0, len(claims))
	for _, id := range slices.Sorted(maps.Keys(claims)) {
		items = append(items, rd.item(id, claims[id]))
	}
	return app.Signals{
		Items:     items,
		Positions: len(positions),
		Notes:     []string{fmt.Sprintf("Read %d listed skills and %d positions.", len(listed), len(positions))},
		Warnings:  warnings,
	}, nil
}

func (rd *Reader) item(id skills.ID, c *claim) evidence.Item {
	years := spanYears(c.positions)
	level := profile.LevelAware
	switch {
	case c.listed && len(c.positions) > 0 && years >= yearsForIndependent:
		level = profile.LevelIndependent
	case c.listed && len(c.positions) > 0:
		level = profile.LevelGuided
	}
	var notes []string
	if c.listed {
		notes = append(notes, "Listed in Skills.csv")
	}
	if len(c.positions) > 0 {
		var titles []string
		for _, p := range c.positions {
			titles = append(titles, p.title)
		}
		notes = append(notes, fmt.Sprintf("mentioned in %d position%s: %s", len(c.positions), plural(len(c.positions)), strings.Join(titles, ", ")))
	}
	note := strings.Join(notes, ", ")
	return evidence.Item{Source: evidence.SourceLinkedIn, SkillID: id, Level: level, Years: years, Note: strings.ToUpper(note[:1]) + note[1:]}
}

func spanYears(positions []position) float64 {
	spans := make([][2]int, 0, len(positions))
	for _, p := range positions {
		spans = append(spans, [2]int{monthIndex(p.start), monthIndex(p.end)})
	}
	slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	months, covered := 0, -1
	for _, s := range spans {
		from := max(s[0], covered+1)
		if s[1] >= from {
			months += s[1] - from + 1
			covered = s[1]
		}
	}
	return math.Floor(float64(months)/monthsPerYear*2) / 2
}

func monthIndex(t time.Time) int {
	return t.Year()*monthsPerYear + int(t.Month()) - 1
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
