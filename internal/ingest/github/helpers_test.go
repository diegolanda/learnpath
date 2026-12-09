package github_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/ingest/github"
	"github.com/diegolanda/learnpath/internal/skills"
)

const fixtureUser = "lena-test"

type request struct {
	method        string
	uri           string
	authorization string
}

type fakeGitHub struct {
	server   *httptest.Server
	mu       sync.Mutex
	requests []request
	answers  map[string]json.RawMessage
	failOn   string
	status   int
	header   http.Header
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "github_api.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	f := &fakeGitHub{header: http.Header{}}
	if err := json.Unmarshal(raw, &f.answers); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, request{method: r.Method, uri: r.URL.RequestURI(), authorization: r.Header.Get("Authorization")})
	f.mu.Unlock()
	if f.failOn != "" && strings.Contains(r.URL.RequestURI(), f.failOn) {
		for k, v := range f.header {
			w.Header()[k] = v
		}
		w.WriteHeader(f.status)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/git/trees/main") && strings.Contains(r.URL.Path, "/empty-repo/") {
		w.WriteHeader(http.StatusConflict)
		return
	}
	answer, ok := f.answers[r.URL.RequestURI()]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(answer)
}

func (f *fakeGitHub) failWith(pathPart string, status int, header http.Header) {
	f.failOn, f.status, f.header = pathPart, status, header
}

func (f *fakeGitHub) client() github.RESTClient {
	return github.RESTClient{BaseURL: f.server.URL, HTTP: f.server.Client()}
}

func (f *fakeGitHub) seen() []request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}

func catalog(t *testing.T) *skills.Graph {
	t.Helper()
	graph, err := skills.Load()
	if err != nil {
		t.Fatalf("load skills: %v", err)
	}
	return graph
}

func importer(t *testing.T, client github.Client, opts github.Options) *github.Importer {
	t.Helper()
	im, err := github.NewImporter(client, catalog(t), opts)
	if err != nil {
		t.Fatalf("NewImporter: %v", err)
	}
	return im
}

func fetch(t *testing.T, im *github.Importer, username string) app.Signals {
	t.Helper()
	signals, err := im.Fetch(context.Background(), username)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	return signals
}

func itemFor(t *testing.T, signals app.Signals, name string) (evidence.Item, bool) {
	t.Helper()
	skill, ok := catalog(t).FindByName(name)
	if !ok {
		t.Fatalf("skill %q is not in the catalog", name)
	}
	i := slices.IndexFunc(signals.Items, func(it evidence.Item) bool { return it.SkillID == skill.ID })
	if i < 0 {
		return evidence.Item{}, false
	}
	return signals.Items[i], true
}

type fakeGH struct {
	binary   string
	argsFile string
	pwdFile  string
}

func newFakeGH(t *testing.T, auth, body, stderr string) fakeGH {
	t.Helper()
	binary, err := filepath.Abs(filepath.Join("testdata", "fake-gh"))
	if err != nil {
		t.Fatalf("fake gh path: %v", err)
	}
	dir := t.TempDir()
	f := fakeGH{binary: binary, argsFile: filepath.Join(dir, "args.txt"), pwdFile: filepath.Join(dir, "pwd.txt")}
	t.Setenv("FAKE_GH_AUTH", auth)
	t.Setenv("FAKE_GH_BODY", body)
	t.Setenv("FAKE_GH_ERROR", stderr)
	t.Setenv("FAKE_GH_ARGS", f.argsFile)
	t.Setenv("FAKE_GH_PWD", f.pwdFile)
	return f
}

func readLines(t *testing.T, file string) []string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read %s: %v", file, err)
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}
