package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/melisakumral/cronlens/internal/crontab"
	"github.com/melisakumral/cronlens/internal/logging"
	"github.com/melisakumral/cronlens/internal/server"
)

func init() {
	register(command{
		name:    "serve",
		usage:   "serve [flags] -f crontab",
		summary: "open the dashboard on 127.0.0.1 with live reload",
		run:     runServe,
	})
}

// serveCtx lets tests stop the server; it is a signal context otherwise.
var serveCtx = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// serveListening is called with the listener address once serving starts.
var serveListening = func(string) {}

func runServe(args []string, stdout, stderr io.Writer) error {
	var c common
	fs := newFlagSet("serve", stderr)
	c.bind(fs, false)
	addr := fs.String("addr", "127.0.0.1:7878", "listen address")
	token := fs.String("token", os.Getenv("CRONLENS_TOKEN"), "access token (default: $CRONLENS_TOKEN, else random and printed at start)")
	allowRemote := fs.Bool("allow-remote", false, "allow listening on a non-loopback address")
	level := fs.String("log-level", "info", "log level: debug, info, warn, error")
	asJSON := fs.Bool("log-json", false, "write logs as JSON")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if c.file == "" && len(pos) == 1 {
		c.file = pos[0]
	}
	if c.file == "" || c.file == "-" {
		return errors.New("-f <crontab file> is required (standard input cannot be watched)")
	}
	log, err := logging.New(stderr, *level, *asJSON)
	if err != nil {
		return err
	}
	loc, err := c.location()
	if err != nil {
		return err
	}
	start, err := c.clock()
	if err != nil {
		return err
	}
	// With -now the clock starts at the given time and keeps ticking.
	began := time.Now()
	now := time.Now
	if c.now != "" {
		now = func() time.Time { return start.Add(time.Since(began)) }
	}
	srv, err := server.New(server.Config{
		Addr:        *addr,
		Token:       *token,
		AllowRemote: *allowRemote,
		Load:        func() (*crontab.File, error) { return c.load() },
		Watch:       c.file,
		Location:    loc,
		Now:         now,
		Logger:      log,
	})
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	url := fmt.Sprintf("http://%s/?token=%s#/overview", ln.Addr(), srv.Token())
	_, _ = fmt.Fprintf(stdout, "cronlens dashboard: %s\n", url)
	log.Info("serving", "addr", ln.Addr().String(), "file", c.file)
	serveListening(ln.Addr().String())
	ctx, stop := serveCtx()
	defer stop()
	return srv.Serve(ctx, ln)
}
