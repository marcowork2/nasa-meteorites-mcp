package dataset

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const (
	header   = "name,id,name_type,class,mass,fall,year,lat,long,geolocation\n"
	oneRow   = header + "Aachen,1,Valid,L5,21,Fell,1880,50.775,6.08333,x\n"
	twoRows  = oneRow + "Aarhus,2,Valid,H6,720,Fell,1951,56.18333,10.23333,x\n"
	official = "https://nasa.example/a.csv"
	mirror   = "https://mirror.example/b.csv"
)

// fakeWeb serves fixed documents and counts the requests.
type fakeWeb struct {
	mu    sync.Mutex
	pages map[string]string
	calls int
}

func (f *fakeWeb) Get(_ context.Context, url string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if body, ok := f.pages[url]; ok {
		return []byte(body), nil
	}
	return nil, errors.New("offline")
}

func newStore(t *testing.T, web *fakeWeb, dir string) *Store {
	t.Helper()
	return &Store{
		Sources: []Source{
			{Name: "official", URL: official},
			{Name: "mirror", URL: mirror, SHA256: checksum([]byte(twoRows))},
		},
		Getter: web,
		Dir:    dir,
		MaxAge: 24 * time.Hour,
		Now:    func() time.Time { return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC) },
	}
}

func mustLoad(t *testing.T, s *Store) *Dataset {
	t.Helper()
	ds, err := s.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

func TestLoadPicksTheFirstSourceThatWorks(t *testing.T) {
	for name, tt := range map[string]struct {
		pages      map[string]string
		wantSource string
		wantLen    int
	}{
		"official first":        {map[string]string{official: oneRow, mirror: twoRows}, "official", 1},
		"official is offline":   {map[string]string{mirror: twoRows}, "mirror", 2},
		"official sends a page": {map[string]string{official: "<html>moved</html>", mirror: twoRows}, "mirror", 2},
	} {
		t.Run(name, func(t *testing.T) {
			ds := mustLoad(t, newStore(t, &fakeWeb{pages: tt.pages}, ""))
			if ds.Info.Source != tt.wantSource || ds.Len() != tt.wantLen || ds.Info.Stale {
				t.Errorf("got %d rows, %+v", ds.Len(), ds.Info)
			}
		})
	}
}

// hangingWeb never answers for the official address.
type hangingWeb struct{ fakeWeb }

func (h *hangingWeb) Get(ctx context.Context, url string) ([]byte, error) {
	if url == official {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return h.fakeWeb.Get(ctx, url)
}

func TestLoadGivesUpOnASourceThatHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStore(t, &fakeWeb{}, "")
		s.Getter = &hangingWeb{fakeWeb{pages: map[string]string{mirror: twoRows}}}
		s.Sources[0].Timeout = 5 * time.Second
		start := time.Now()
		if ds := mustLoad(t, s); ds.Info.Source != "mirror" {
			t.Errorf("source = %s", ds.Info.Source)
		}
		if waited := time.Since(start); waited != 5*time.Second {
			t.Errorf("waited %s, want 5s", waited)
		}
	})
}

func TestLoadStopsWhenTheCallerGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		web := &hangingWeb{fakeWeb{pages: map[string]string{mirror: twoRows}}}
		s := newStore(t, &fakeWeb{}, "")
		s.Getter = web
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := s.Load(ctx); !errors.Is(err, context.DeadlineExceeded) || web.calls != 0 {
			t.Errorf("err = %v after %d more requests", err, web.calls)
		}
	})
}

func TestLoadRefusesAChangedMirror(t *testing.T) {
	web := &fakeWeb{pages: map[string]string{mirror: oneRow}}
	_, err := newStore(t, web, "").Load(t.Context())
	if err == nil || !strings.Contains(err.Error(), "checksum") || !strings.Contains(err.Error(), "offline") {
		t.Errorf("err = %v, want the reason for each source", err)
	}
}

func TestLoadTriesAgainAfterAFailure(t *testing.T) {
	web := &fakeWeb{}
	s := newStore(t, web, t.TempDir())
	if _, err := s.Load(t.Context()); err == nil {
		t.Fatal("no error while offline")
	}
	web.pages = map[string]string{official: oneRow}
	mustLoad(t, s)
}

func TestLoadDownloadsOnceForConcurrentCallers(t *testing.T) {
	web := &fakeWeb{pages: map[string]string{official: oneRow}}
	s := newStore(t, web, "")
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := s.Load(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if web.calls != 1 {
		t.Errorf("%d downloads, want 1", web.calls)
	}
}

func TestLoadUsesTheDiskCache(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "folder")
	mustLoad(t, newStore(t, &fakeWeb{pages: map[string]string{official: oneRow}}, dir))

	t.Run("fresh: no request", func(t *testing.T) {
		web := &fakeWeb{}
		ds := mustLoad(t, newStore(t, web, dir))
		if web.calls != 0 || ds.Len() != 1 || ds.Info.Source != "official" || ds.Info.Stale {
			t.Errorf("%d requests, %+v", web.calls, ds.Info)
		}
	})
	t.Run("old and offline: used, but marked", func(t *testing.T) {
		s := newStore(t, &fakeWeb{}, dir)
		later := s.Now().Add(48 * time.Hour)
		s.Now = func() time.Time { return later }
		if ds := mustLoad(t, s); !ds.Info.Stale || ds.Len() != 1 {
			t.Errorf("info = %+v", ds.Info)
		}
	})
	t.Run("old and online: refreshed", func(t *testing.T) {
		s := newStore(t, &fakeWeb{pages: map[string]string{official: twoRows}}, dir)
		later := s.Now().Add(48 * time.Hour)
		s.Now = func() time.Time { return later }
		if ds := mustLoad(t, s); ds.Info.Stale || ds.Len() != 2 || !ds.Info.FetchedAt.Equal(later) {
			t.Errorf("%d rows, info = %+v", ds.Len(), ds.Info)
		}
	})
}

func TestLoadIgnoresADamagedCache(t *testing.T) {
	for name, damage := range map[string]func(dir string) error{
		"data changed": func(dir string) error { return os.WriteFile(filepath.Join(dir, dataFile), []byte(twoRows), 0o600) },
		"data gone":    func(dir string) error { return os.Remove(filepath.Join(dir, dataFile)) },
		"info broken":  func(dir string) error { return os.WriteFile(filepath.Join(dir, infoFile), []byte("{"), 0o600) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			web := &fakeWeb{pages: map[string]string{official: oneRow}}
			mustLoad(t, newStore(t, web, dir))
			if err := damage(dir); err != nil {
				t.Fatal(err)
			}
			if ds := mustLoad(t, newStore(t, web, dir)); ds.Len() != 1 || web.calls != 2 {
				t.Errorf("%d rows after %d downloads, want 1 after 2", ds.Len(), web.calls)
			}
		})
	}
}

func TestLoadWorksWithoutAWritableCache(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	mustLoad(t, newStore(t, &fakeWeb{pages: map[string]string{official: oneRow}}, file))
}

func TestDefaultSourcesPinTheMirror(t *testing.T) {
	for _, s := range DefaultSources[1:] {
		if len(s.SHA256) != 64 {
			t.Errorf("%s has no checksum", s.Name)
		}
	}
}
