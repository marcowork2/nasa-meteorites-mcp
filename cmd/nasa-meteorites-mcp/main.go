// Command nasa-meteorites-mcp is an MCP server with NASA data about
// meteorites and fireballs. It can also export the whole dataset.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/marcowork2/nasa-meteorites-mcp/internal/asteroid"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/dataset"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/export"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/fetch"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/fireball"
	"github.com/marcowork2/nasa-meteorites-mcp/internal/server"
)

// version is set by the release build.
var version = ""

const cacheMaxAge = 7 * 24 * time.Hour

const usage = `usage: nasa-meteorites-mcp [command]

Without a command it speaks MCP over standard input and output.

commands:
  export [format]   write all meteorites to standard output, as jsonl (default),
                    geojson or csv
  version           print the version`

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "dev"
}

func cacheDir(getenv func(string) string) string {
	if dir := getenv("METEORITES_CACHE_DIR"); dir != "" {
		return dir
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "" // no home folder, for example in a container: no disk cache
	}
	return filepath.Join(base, server.Name)
}

type app struct {
	store     server.Meteorites
	fireballs server.Fireballs
	asteroids server.Asteroids
	stdout    io.Writer
	transport mcp.Transport
}

func newApp() *app {
	client := fetch.New(server.Name + "/" + buildVersion())
	return &app{
		store: &dataset.Store{
			Sources: dataset.DefaultSources,
			Getter:  client,
			Dir:     cacheDir(os.Getenv),
			MaxAge:  cacheMaxAge,
			Now:     time.Now,
		},
		fireballs: &fireball.Client{Getter: client, BaseURL: fireball.DefaultURL},
		asteroids: &asteroid.Client{Getter: client, ApproachURL: asteroid.ApproachURL, RiskURL: asteroid.RiskURL, Now: time.Now},
		stdout:    os.Stdout,
		transport: &mcp.StdioTransport{},
	}
}

func (a *app) run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return server.New(buildVersion(), server.Sources{
			Meteorites: a.store, Fireballs: a.fireballs, Asteroids: a.asteroids,
		}).Run(ctx, a.transport)
	}
	switch {
	case args[0] == "export" && len(args) == 1:
		return a.export(ctx, "jsonl")
	case args[0] == "export" && len(args) == 2:
		return a.export(ctx, args[1])
	case len(args) == 1 && (args[0] == "version" || args[0] == "--version"):
		_, err := fmt.Fprintln(a.stdout, server.Name, buildVersion())
		return err
	}
	return errors.New(usage)
}

func (a *app) export(ctx context.Context, format string) error {
	ds, err := a.store.Load(ctx)
	if err != nil {
		return err
	}
	return export.Write(a.stdout, format, ds.All())
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := newApp().run(ctx, os.Args[1:])
	interrupted := ctx.Err() != nil
	stop()
	if err != nil && !interrupted {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
