// Command tuxpods runs the AirPods daemon and controls it from the shell.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/kevin/tuxpods/internal/aap"
	"github.com/kevin/tuxpods/internal/daemon"
	"github.com/kevin/tuxpods/internal/ipc"
	"github.com/kevin/tuxpods/internal/mpris"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = ""

const usage = `usage: tuxpods <command>

  daemon [-address MAC] [-pause-when both|either] [-duck] [-v]
  status [-json]
  watch                       stream state as JSON lines
  noise off|anc|transparency|adaptive
  set one-bud-anc|volume-swipe|adaptive-volume|conversation-awareness on|off
  version
`

var errUsage = errors.New("invalid usage")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	err := run(ctx, os.Args[1:], os.Stdout)

	stop()

	switch {
	case err == nil:
	case errors.Is(err, errUsage):
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, "tuxpods:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}

	cmd, rest := args[0], args[1:]

	switch cmd {
	case "daemon":
		return runDaemon(ctx, rest)
	case "status":
		return runStatus(ctx, rest, out)
	case "watch":
		return runWatch(ctx, out)
	case "noise":
		return runNoise(ctx, rest)
	case "set":
		return runSet(ctx, rest)
	case "version":
		_, err := fmt.Fprintln(out, buildVersion())

		return err
	default:
		return errUsage
	}
}

func buildVersion() string {
	if version != "" {
		return version
	}

	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}

	return "dev"
}

func runDaemon(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
	address := fs.String("address", "", "only handle this device (default: any AirPods)")
	pauseWhen := fs.String("pause-when", string(daemon.PauseWhenBothOut), "pause when `both` or `either` pod is out of the ear")
	duck := fs.Bool("duck", false, "lower volume while someone speaks to you (conversation awareness)")
	verbose := fs.Bool("v", false, "debug logging")

	if err := fs.Parse(args); err != nil {
		return errUsage
	}

	policy, err := daemon.ParsePauseWhen(*pauseWhen)
	if err != nil {
		return err
	}

	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	socket, err := ipc.SocketPath()
	if err != nil {
		return err
	}

	media, err := mpris.New()
	if err != nil {
		return err
	}
	defer func() { _ = media.Close() }()

	d, err := daemon.New(daemon.Config{
		Address:          *address,
		PauseWhen:        policy,
		DuckConversation: *duck,
		Log:              log,
	}, media)
	if err != nil {
		return fmt.Errorf("configure daemon: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	serveErr := make(chan error, 1)

	go func() { serveErr <- ipc.Serve(ctx, socket, d) }()

	runErr := d.Run(ctx)

	cancel()

	if err := <-serveErr; err != nil && runErr == nil {
		return fmt.Errorf("serve clients: %w", err)
	}

	return runErr
}

func runStatus(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "print JSON")

	if err := fs.Parse(args); err != nil {
		return errUsage
	}

	resp, err := request(ctx, ipc.Request{Cmd: "status"})
	if err != nil {
		return err
	}

	if *asJSON {
		return json.NewEncoder(out).Encode(resp.State)
	}

	return printState(out, resp.State)
}

func runWatch(ctx context.Context, out io.Writer) error {
	socket, err := ipc.SocketPath()
	if err != nil {
		return err
	}

	dec, conn, err := ipc.Call(ctx, socket, ipc.Request{Cmd: "watch"})
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	enc := json.NewEncoder(out)

	for {
		var r ipc.Response
		if err := dec.Decode(&r); err != nil {
			if ctx.Err() != nil {
				return nil
			}

			return fmt.Errorf("read update: %w", err)
		}

		if err := enc.Encode(r.State); err != nil {
			return fmt.Errorf("write update: %w", err)
		}
	}
}

func runNoise(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errUsage
	}

	if _, ok := aap.ParseNoiseMode(args[0]); !ok {
		return fmt.Errorf("unknown noise mode %q", args[0])
	}

	_, err := request(ctx, ipc.Request{Cmd: "noise", Value: args[0]})

	return err
}

func runSet(ctx context.Context, args []string) error {
	if len(args) != 2 {
		return errUsage
	}

	if _, ok := aap.ParseSetting(args[0]); !ok {
		return fmt.Errorf("unknown setting %q", args[0])
	}

	if args[1] != "on" && args[1] != "off" {
		return fmt.Errorf("expected on or off, got %q", args[1])
	}

	_, err := request(ctx, ipc.Request{Cmd: "set", Name: args[0], Enabled: args[1] == "on"})

	return err
}

func request(ctx context.Context, req ipc.Request) (*ipc.Response, error) {
	socket, err := ipc.SocketPath()
	if err != nil {
		return nil, err
	}

	dec, conn, err := ipc.Call(ctx, socket, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	var r ipc.Response
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("read reply: %w", err)
	}

	if r.Error != "" {
		return nil, errors.New(r.Error)
	}

	return &r, nil
}
