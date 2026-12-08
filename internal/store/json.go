package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/profile"
)

const (
	fileVersion = 2
	dirPerm     = 0o700
)

var (
	ErrEmptyID         = errors.New("profile id is empty")
	ErrUnknownVersion  = errors.New("store file has an unknown version")
	ErrCorruptStore    = errors.New("store file cannot be decoded")
	ErrInvalidOnDisk   = errors.New("stored profile is invalid")
	ErrInvalidToSave   = errors.New("profile to save is invalid")
	ErrProfileIDDiffer = errors.New("stored profile id does not match its key")
)

type JSONStore struct {
	path string
	mu   sync.Mutex
}

type document struct {
	Version  int                        `json:"version"`
	Profiles map[string]profile.Profile `json:"profiles"`
}

func NewJSONStore(path string) *JSONStore {
	return &JSONStore{path: path}
}

func (s *JSONStore) Load(ctx context.Context, id string) (profile.Profile, error) {
	if err := checkRequest(ctx, id); err != nil {
		return profile.Profile{}, fmt.Errorf("load profile: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.read()
	if err != nil {
		return profile.Profile{}, fmt.Errorf("load profile %q: %w", id, err)
	}
	p, ok := doc.Profiles[id]
	if !ok {
		return profile.Profile{}, fmt.Errorf("load profile %q: %w", id, app.ErrProfileNotFound)
	}
	return p, nil
}

func (s *JSONStore) Save(ctx context.Context, p profile.Profile) error {
	_, err := s.Update(ctx, p.ID, func(profile.Profile) (profile.Profile, error) { return p, nil })
	return err
}

func (s *JSONStore) Update(ctx context.Context, id string, change func(profile.Profile) (profile.Profile, error)) (profile.Profile, error) {
	if err := checkRequest(ctx, id); err != nil {
		return profile.Profile{}, fmt.Errorf("save profile: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.read()
	if err != nil {
		return profile.Profile{}, fmt.Errorf("save profile %q: %w", id, err)
	}
	current, ok := doc.Profiles[id]
	if !ok {
		current = profile.New(id)
	}
	next, err := change(current)
	if err != nil {
		return profile.Profile{}, fmt.Errorf("save profile %q: %w", id, err)
	}
	if err := checkToSave(id, next); err != nil {
		return profile.Profile{}, fmt.Errorf("save profile %q: %w", id, err)
	}
	doc.Profiles[id] = next
	if err := s.write(doc); err != nil {
		return profile.Profile{}, fmt.Errorf("save profile %q: %w", id, err)
	}
	return next, nil
}

func (s *JSONStore) Delete(ctx context.Context, id string) error {
	if err := checkRequest(ctx, id); err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.read()
	if err != nil {
		return fmt.Errorf("delete profile %q: %w", id, err)
	}
	if _, ok := doc.Profiles[id]; !ok {
		return fmt.Errorf("delete profile %q: %w", id, app.ErrProfileNotFound)
	}
	delete(doc.Profiles, id)
	if err := s.write(doc); err != nil {
		return fmt.Errorf("delete profile %q: %w", id, err)
	}
	return nil
}

func checkRequest(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(id) == "" {
		return ErrEmptyID
	}
	return nil
}

func checkToSave(id string, p profile.Profile) error {
	if p.ID != id {
		return fmt.Errorf("profile id %q: %w", p.ID, ErrProfileIDDiffer)
	}
	if err := p.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidToSave, err)
	}
	return nil
}

func (s *JSONStore) read() (document, error) {
	empty := document{Version: fileVersion, Profiles: map[string]profile.Profile{}}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return document{}, fmt.Errorf("read store: %w", err)
	}
	var header struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return document{}, fmt.Errorf("%s: %w: %w", s.path, ErrCorruptStore, err)
	}
	if header.Version != fileVersion {
		return document{}, fmt.Errorf("%s version %d: %w", s.path, header.Version, ErrUnknownVersion)
	}
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return document{}, fmt.Errorf("%s: %w: %w", s.path, ErrCorruptStore, err)
	}
	if doc.Profiles == nil {
		doc.Profiles = empty.Profiles
	}
	if err := checkProfiles(doc.Profiles); err != nil {
		return document{}, fmt.Errorf("%s: %w", s.path, err)
	}
	return doc, nil
}

func checkProfiles(profiles map[string]profile.Profile) error {
	for id, p := range profiles {
		if strings.TrimSpace(id) == "" {
			return ErrEmptyID
		}
		if p.ID != id {
			return fmt.Errorf("key %q holds id %q: %w", id, p.ID, ErrProfileIDDiffer)
		}
		if err := p.Validate(); err != nil {
			return fmt.Errorf("profile %q: %w: %w", id, ErrInvalidOnDisk, err)
		}
	}
	return nil
}

func (s *JSONStore) write(doc document) error {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(s.path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	if err := fillAndClose(tmp, data); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("replace store file: %w", err)
	}
	return nil
}

func fillAndClose(f *os.File, data []byte) error {
	_, writeErr := f.Write(data)
	syncErr := f.Sync()
	closeErr := f.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}
	return nil
}
