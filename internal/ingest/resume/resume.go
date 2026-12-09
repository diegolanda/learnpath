package resume

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

const MaxSize = 200 << 10

const namedNote = "Named in the resume"

type Reader struct {
	graph *skills.Graph
}

func NewReader(graph *skills.Graph) *Reader {
	return &Reader{graph: graph}
}

func (rd *Reader) Read(ctx context.Context, text string) (app.Signals, error) {
	if len(text) > MaxSize {
		return app.Signals{}, fmt.Errorf("resume is %d bytes, more than %d: %w", len(text), MaxSize, app.ErrResumeTooLarge)
	}
	if !utf8.ValidString(text) {
		return app.Signals{}, app.ErrResumeNotText
	}
	if strings.TrimSpace(text) == "" {
		return app.Signals{}, app.ErrResumeEmpty
	}
	text = strings.TrimPrefix(text, "\ufeff")
	if err := ctx.Err(); err != nil {
		return app.Signals{}, err
	}
	var items []evidence.Item
	for _, s := range rd.graph.Mentions(text) {
		items = append(items, evidence.Item{Source: evidence.SourceResume, SkillID: s.ID, Level: profile.LevelAware, Note: namedNote})
	}
	return app.Signals{
		Items:      items,
		Notes:      []string{fmt.Sprintf("The resume has %d words and names %d catalog skills.", len(strings.Fields(text)), len(items))},
		ResumeText: text,
	}, nil
}
