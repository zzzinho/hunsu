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
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"hunsu/internal/agent"
	"hunsu/internal/changes"
	"hunsu/internal/mcp"
	"hunsu/internal/screen"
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

// 실행 인자로 받으면 프로세스 목록에 보인다.
const tokenVariable = "HUNSU_MCP_TOKEN"

var errServeFolder = errors.New("give exactly one folder")

var defaultHosts = []string{"127.0.0.1", "localhost"}

type hostList []string

func (h *hostList) String() string     { return strings.Join(*h, ",") }
func (h *hostList) Set(v string) error { *h = append(*h, v); return nil }

func parseServeArgs(args []string, output io.Writer) (serveOptions, error) {
	flags := flag.NewFlagSet("hunsu serve", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.Usage = func() {
		fmt.Fprintln(output, "Usage: hunsu serve [flags] <folder>\n\nServes the v3 project folder. Does not open the browser. The folder must exist.\n\n"+
			"Set "+tokenVariable+" to open the MCP server at /mcp. Agents send it as Authorization: Bearer <token>.\n\nFlags:")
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
	token := strings.TrimSpace(os.Getenv(tokenVariable))
	handler, stopHandler, err := serveHandler(ws, opts.hosts, token)
	if err != nil {
		return err
	}
	defer stopHandler()
	ln, err := net.Listen("tcp", opts.addr)
	if err != nil {
		return err
	}
	fmt.Printf("hunsu: serving %s at http://%s/ (hosts: %s)\n", opts.dir, ln.Addr(), strings.Join(opts.hosts, ", "))
	if token == "" {
		fmt.Printf("MCP is off: set %s to let an agent read and change the design at /mcp\n", tokenVariable)
	} else {
		fmt.Printf("MCP server: /mcp (header Authorization: Bearer <%s>)\n", tokenVariable)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serve(ctx, ln, handler)
}

// serveHandler 는 프로젝트 하나를 화면과 에이전트에 연다. token 이 비면 에이전트에는 열지 않는다. 다 쓰면 stop 을 부른다.
func serveHandler(ws *workspace.Workspace, hosts []string, token string) (h http.Handler, stop func() error, err error) {
	ui, err := fs.Sub(studioFiles, "studio")
	if err != nil {
		return nil, nil, err
	}
	baseCSS, err := fs.ReadFile(ui, "frame.css")
	if err != nil {
		return nil, nil, err
	}
	live := screen.New()
	log, err := changes.Open(ws, live.Changed)
	if err != nil {
		return nil, nil, err
	}
	live.Changed(log.Seq())
	options := studio.Options{Workspace: ws, Changes: log, Screen: live, UI: ui, Hosts: hosts}
	if token != "" {
		info := mcp.Info{Name: "hunsu", Version: version()}
		options.MCP = mcp.RequireToken(token, mcp.NewServer(info, agent.Instructions, agent.Tools(ws, log, live, string(baseCSS))...))
	}
	return studio.New(options), log.Close, nil
}
