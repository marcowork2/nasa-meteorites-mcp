// Package dataset gets the meteorite dataset: from memory, from the disk
// cache, or from the first source that works.
package dataset

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/meteorite"
)

// Source is a place that publishes the dataset.
type Source struct {
	Name string
	URL  string
	// SHA256 pins the content. Empty means that the content may change.
	SHA256 string
	// Timeout limits the download, retries included. Zero means no limit.
	Timeout time.Duration
}

// DefaultSources are tried in this order. NASA took its own copy offline, so
// the pinned public mirror of that copy is the fallback.
var DefaultSources = []Source{
	{
		Name: "NASA Open Data Portal",
		URL:  "https://data.nasa.gov/docs/legacy/meteorite_landings/Meteorite_Landings.csv",
		// This address sometimes accepts a request and then stays silent.
		Timeout: 5 * time.Second,
	},
	{
		Name:   "TidyTuesday mirror of the NASA dataset (June 2019)",
		URL:    "https://raw.githubusercontent.com/rfordatascience/tidytuesday/4dc81d178d8c05b731a9fbbc016b602824909084/data/2019/2019-06-11/meteorites.csv",
		SHA256: "dea9a2f630c660d0d9d53cfbcb49eecb376bfe756199013c007d8846a540856b",
	},
}

// Info describes where the loaded data came from.
type Info struct {
	Source    string    `json:"source"`
	URL       string    `json:"url"`
	SHA256    string    `json:"sha256"`
	FetchedAt time.Time `json:"fetched_at"`
	// Stale is set when the cache is old but no source could refresh it.
	Stale bool `json:"stale"`
}

// Dataset is the parsed data with its origin.
type Dataset struct {
	*meteorite.Catalog
	Info Info
}

// Getter downloads a document.
type Getter interface {
	Get(ctx context.Context, url string) ([]byte, error)
}

// Store loads the dataset once and keeps it. It is safe for concurrent use.
type Store struct {
	Sources []Source
	Getter  Getter
	// Dir is the cache folder. Empty turns the disk cache off.
	Dir string
	// MaxAge is how long a cached copy is used without asking the sources.
	MaxAge time.Duration
	Now    func() time.Time

	mu     sync.Mutex
	loaded *Dataset
}

const (
	dataFile = "meteorites.csv"
	infoFile = "meteorites.json"
)

// Load returns the dataset. A failed load is not remembered, so the next call
// tries again.
func (s *Store) Load(ctx context.Context) (*Dataset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded != nil {
		return s.loaded, nil
	}

	cached, cacheErr := s.readCache()
	if cacheErr == nil && s.Now().Sub(cached.Info.FetchedAt) < s.MaxAge {
		s.loaded = cached
		return cached, nil
	}
	fresh, err := s.download(ctx)
	if err == nil {
		s.loaded = fresh
		return fresh, nil
	}
	if cacheErr == nil {
		cached.Info.Stale = true
		s.loaded = cached
		return cached, nil
	}
	return nil, err
}

func (s *Store) download(ctx context.Context) (*Dataset, error) {
	failures := []error{errors.New("no source for the meteorite dataset works")}
	for _, src := range s.Sources {
		if err := ctx.Err(); err != nil {
			return nil, err // the caller gave up, so do not try the next source
		}
		raw, err := s.get(ctx, src)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", src.Name, err))
			continue
		}
		sum := checksum(raw)
		if src.SHA256 != "" && sum != src.SHA256 {
			failures = append(failures, fmt.Errorf("%s: checksum is %s, expected %s", src.Name, sum, src.SHA256))
			continue
		}
		ds, err := s.parse(raw, Info{Source: src.Name, URL: src.URL, SHA256: sum, FetchedAt: s.Now().UTC()})
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", src.Name, err))
			continue
		}
		// The cache only saves time. The data is good without it.
		_ = s.writeCache(raw, ds.Info)
		return ds, nil
	}
	return nil, errors.Join(failures...)
}

func (s *Store) get(ctx context.Context, src Source) ([]byte, error) {
	if src.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, src.Timeout)
		defer cancel()
	}
	return s.Getter.Get(ctx, src.URL)
}

func (s *Store) parse(raw []byte, info Info) (*Dataset, error) {
	items, err := meteorite.ParseCSV(bytes.NewReader(raw), s.Now().Year())
	if err != nil {
		return nil, err
	}
	return &Dataset{Catalog: meteorite.NewCatalog(items), Info: info}, nil
}

func (s *Store) readCache() (*Dataset, error) {
	if s.Dir == "" {
		return nil, os.ErrNotExist
	}
	meta, err := os.ReadFile(filepath.Join(s.Dir, infoFile))
	if err != nil {
		return nil, err
	}
	var info Info
	if err := json.Unmarshal(meta, &info); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(s.Dir, dataFile))
	if err != nil {
		return nil, err
	}
	if checksum(raw) != info.SHA256 {
		return nil, errors.New("the cached dataset is damaged")
	}
	return s.parse(raw, info)
}

func (s *Store) writeCache(raw []byte, info Info) error {
	if s.Dir == "" {
		return nil
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	meta, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	// The checksum in the info file covers the data file, so a crash between
	// the two writes gives a cache that is ignored, not one that is wrong.
	if err := writeAtomic(filepath.Join(s.Dir, dataFile), raw); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.Dir, infoFile), meta)
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(data)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func checksum(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
