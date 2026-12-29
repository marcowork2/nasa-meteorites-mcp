package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/dataset"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/meteorite"
)

type fakeStore struct{ err error }

func (f fakeStore) Load(context.Context) (*dataset.Dataset, error) {
	items := []meteorite.Meteorite{{ID: 1, Name: "Aachen", Fall: meteorite.Fell}, {ID: 2, Name: "Aarhus", Fall: meteorite.Fell}}
	return &dataset.Dataset{Catalog: meteorite.NewCatalog(items)}, f.err
}

type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestExportWritesOneLinePerMeteorite(t *testing.T) {
	var out bytes.Buffer
	a := &app{store: fakeStore{}, stdout: &out}
	if err := a.run(t.Context(), []string{"export"}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"name":"Aachen"`) || !strings.Contains(lines[0], `"mass_g":null`) {
		t.Errorf("got %s", out.String())
	}
}

func TestExportAcceptsAFormat(t *testing.T) {
	var out bytes.Buffer
	a := &app{store: fakeStore{}, stdout: &out}
	if err := a.run(t.Context(), []string{"export", "geojson"}); err != nil || !strings.Contains(out.String(), "FeatureCollection") {
		t.Errorf("%v, got %s", err, out.String())
	}
	if err := a.run(t.Context(), []string{"export", "xml"}); err == nil || !strings.Contains(err.Error(), "geojson") {
		t.Errorf("xml: err = %v, want the formats", err)
	}
}

func TestExportReportsFailures(t *testing.T) {
	down := errors.New("down")
	if err := (&app{store: fakeStore{err: down}}).run(t.Context(), []string{"export"}); !errors.Is(err, down) {
		t.Errorf("source: err = %v", err)
	}
	if err := (&app{store: fakeStore{}, stdout: brokenPipe{}}).run(t.Context(), []string{"export"}); err == nil {
		t.Error("output: no error")
	}
}

func TestVersionAndUsage(t *testing.T) {
	var out bytes.Buffer
	a := &app{stdout: &out}
	if err := a.run(t.Context(), []string{"version"}); err != nil || !strings.HasPrefix(out.String(), "nasa-meteorites-mcp ") {
		t.Errorf("version: %q, %v", out.String(), err)
	}
	for _, args := range [][]string{{"help"}, {"export", "csv", "x"}, {"version", "x"}} {
		if err := a.run(t.Context(), args); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: err = %v, want the usage", args, err)
		}
	}
}

func TestReleaseVersionWins(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = "1.2.3"
	if got := buildVersion(); got != "1.2.3" {
		t.Errorf("version = %s", got)
	}
}

func TestCacheDir(t *testing.T) {
	if got := cacheDir(func(string) string { return "/tmp/x" }); got != "/tmp/x" {
		t.Errorf("override: %s", got)
	}
	base, err := os.UserCacheDir()
	if err != nil {
		t.Skip("no home folder")
	}
	if got := cacheDir(func(string) string { return "" }); got != filepath.Join(base, "nasa-meteorites-mcp") {
		t.Errorf("default: %s", got)
	}
}

func TestRunServesMCP(t *testing.T) {
	clientSide, serverSide := mcp.NewInMemoryTransports()
	a := newApp()
	a.store, a.transport = fakeStore{}, serverSide
	done := make(chan error, 1)
	go func() { done <- a.run(t.Context(), nil) }()

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := cs.InitializeResult().ServerInfo.Name; got != "nasa-meteorites-mcp" {
		t.Errorf("server name = %s", got)
	}
	if err := cs.Close(); err != nil {
		t.Error(err)
	}
	if err := <-done; err != nil {
		t.Errorf("run: %v", err)
	}
}
