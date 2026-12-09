package linkedin

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/skills"
)

const (
	MaxArchiveSize = 20 << 20
	maxEntries     = 500
	maxCSVSize     = 4 << 20
	skillsFile     = "skills.csv"
	positionsFile  = "positions.csv"
)

type Reader struct {
	graph   *skills.Graph
	matcher matcher
	now     func() time.Time
}

func NewReader(graph *skills.Graph, now func() time.Time) *Reader {
	if now == nil {
		now = time.Now
	}
	return &Reader{graph: graph, matcher: newMatcher(graph), now: now}
}

func (rd *Reader) Read(ctx context.Context, archive io.ReaderAt, size int64) (app.Signals, error) {
	if size > MaxArchiveSize {
		return app.Signals{}, fmt.Errorf("export is %d bytes, more than %d: %w", size, MaxArchiveSize, app.ErrExportTooLarge)
	}
	files, err := openExport(archive, size)
	if err != nil {
		return app.Signals{}, err
	}
	if err := ctx.Err(); err != nil {
		return app.Signals{}, err
	}
	listed, err := readColumn(files[skillsFile], "Name")
	if err != nil {
		return app.Signals{}, fmt.Errorf("read Skills.csv: %v: %w", err, app.ErrNotLinkedInExport)
	}
	var positions []position
	var warnings []string
	if raw, ok := files[positionsFile]; ok {
		positions, warnings, err = readPositions(raw, rd.now())
		if err != nil {
			return app.Signals{}, fmt.Errorf("read Positions.csv: %w", err)
		}
	} else {
		warnings = append(warnings, "The export has no Positions.csv, so years come from nothing.")
	}
	return rd.signals(ctx, listed, positions, limitWarnings(warnings))
}

func openExport(archive io.ReaderAt, size int64) (map[string][]byte, error) {
	zr, err := zip.NewReader(archive, size)
	if err != nil {
		return nil, fmt.Errorf("open export: %v: %w", err, app.ErrNotLinkedInExport)
	}
	if len(zr.File) > maxEntries {
		return nil, fmt.Errorf("export has %d entries, more than %d: %w", len(zr.File), maxEntries, app.ErrExportTooLarge)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		name := strings.ToLower(path.Base(f.Name))
		if name != skillsFile && name != positionsFile {
			continue
		}
		if _, seen := files[name]; seen {
			return nil, fmt.Errorf("export holds %s twice: %w", name, app.ErrNotLinkedInExport)
		}
		data, err := readEntry(f)
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	if _, ok := files[skillsFile]; !ok {
		return nil, app.ErrExportHasNoSkills
	}
	return files, nil
}

func readEntry(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxCSVSize {
		return nil, fmt.Errorf("%s unpacks to %d bytes: %w", f.Name, f.UncompressedSize64, app.ErrExportTooLarge)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("open %s: %v: %w", f.Name, err, app.ErrNotLinkedInExport)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxCSVSize+1))
	if err != nil {
		return nil, fmt.Errorf("unpack %s: %v: %w", f.Name, err, app.ErrNotLinkedInExport)
	}
	if len(data) > maxCSVSize {
		return nil, fmt.Errorf("%s unpacks to more than %d bytes: %w", f.Name, maxCSVSize, app.ErrExportTooLarge)
	}
	return data, nil
}

const maxWarnings = 5

func limitWarnings(warnings []string) []string {
	if len(warnings) <= maxWarnings {
		return warnings
	}
	return append(warnings[:maxWarnings:maxWarnings], fmt.Sprintf("%d more rows were skipped for the same kinds of reasons.", len(warnings)-maxWarnings))
}

func readTable(data []byte, required ...string) ([]map[string]string, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("header: %w", err)
	}
	for _, column := range required {
		if !slices.ContainsFunc(header, func(h string) bool { return strings.TrimSpace(h) == column }) {
			return nil, fmt.Errorf("column %q is missing", column)
		}
	}
	var rows []map[string]string
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}
		if err != nil {
			return nil, err
		}
		row := make(map[string]string, len(header))
		for i, name := range header {
			if i < len(record) {
				row[strings.TrimSpace(name)] = strings.TrimSpace(record[i])
			}
		}
		rows = append(rows, row)
	}
}

func readColumn(data []byte, column string) ([]string, error) {
	rows, err := readTable(data, column)
	if err != nil {
		return nil, err
	}
	var values []string
	for _, row := range rows {
		if v := row[column]; v != "" {
			values = append(values, v)
		}
	}
	return values, nil
}
