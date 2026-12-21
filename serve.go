package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"hunsu/internal/studio"
	"hunsu/internal/workspace"
)

//go:embed studio
var studioFiles embed.FS

type serveOptions struct {
	dir   string
	addr  string
	hosts []string
}

var errServeFolder = errors.New("give exactly one folder")

var defaultHosts = []string{"127.0.0.1", "localhost"}

type hostList []string

func (h *hostList) String() string     { return strings.Join(*h, ",") }
func (h *hostList) Set(v string) error { *h = append(*h, v); return nil }

func parseServeArgs(args []string, output io.Writer) (serveOptions, error) {
	flags := flag.NewFlagSet("hunsu serve", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.Usage = func() {
		fmt.Fprintln(output, "Usage: hunsu serve [flags] <folder>\n\nServes the v3 project folder. Does not open the browser. The folder must exist.\n\nFlags:")
		flags.PrintDefaults()
	}
	addr := flags.String("addr", "127.0.0.1:7790", "address to listen on")
	var hosts hostList
	flags.Var(&hosts, "host", "host name to accept, repeatable (default: 127.0.0.1, localhost)")
	if err := flags.Parse(args); err != nil {
		return serveOptions{}, err
	}
	if flags.NArg() != 1 {
		fmt.Fprintln(output, errServeFolder)
		flags.Usage()
		return serveOptions{}, errServeFolder
	}
	if len(hosts) == 0 {
		hosts = defaultHosts
	}
	return serveOptions{dir: flags.Arg(0), addr: *addr, hosts: hosts}, nil
}

func serveMain(args []string) int {
	opts, err := parseServeArgs(args, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return 2
	}
	if err := runServe(opts); err != nil {
		fmt.Fprintln(os.Stderr, "hunsu serve:", err)
		return 1
	}
	return 0
}

func runServe(opts serveOptions) error {
	ws, err := workspace.Open(opts.dir)
	if err != nil {
		return err
	}
	defer ws.Close()
	ui, err := fs.Sub(studioFiles, "studio")
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", opts.addr)
	if err != nil {
		return err
	}
	fmt.Printf("hunsu: serving %s at http://%s/ (hosts: %s)\n", opts.dir, ln.Addr(), strings.Join(opts.hosts, ", "))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serve(ctx, ln, studio.New(ws, ui, opts.hosts))
}
