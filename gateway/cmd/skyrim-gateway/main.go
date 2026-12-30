// skyrim-gateway is the SkyrimTools MCP orchestrator: a shared per-user daemon over the SkyrimTools backends.
//
//	skyrim-gateway                 stdio MCP server for a client: relays to the per-user daemon, starting it if needed
//	skyrim-gateway daemon          run the daemon in the foreground (normally the shim starts it detached)
//	skyrim-gateway status          print gateway_status of the running daemon (exit 1 when none runs)
//	skyrim-gateway stop            stop the running daemon and its backends
//	skyrim-gateway version
//
// Flags: --pipe NAME, --config FILE, --policy FILE, --policy-mode guarded|strict|readonly|permissive,
// --lazy-tools, --idle-exit DURATION. See docs/design/gateway.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Se4u01a/SkyrimTools/gateway/internal/backend"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/config"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/daemon"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/pipe"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/policy"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/winenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var version = "0.1.0-dev" // set by -ldflags "-X main.version=..."

const maxLogBytes = 5 * 1024 * 1024

var (
	logPathOnce   sync.Once
	cachedLogPath string
)

type cliOpts struct {
	pipeName   string
	cfgPath    string
	policyPath string
	policyMode string
	lazyTools  bool
	idle       time.Duration
}

func main() {
	cmd := ""
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("skyrim-gateway", flag.ExitOnError)
	var opts cliOpts
	fs.StringVar(&opts.pipeName, "pipe", pipe.DefaultName(), "daemon pipe name")
	fs.StringVar(&opts.cfgPath, "config", "", "JSON file with backend specs (default: the repo launchers)")
	fs.StringVar(&opts.policyPath, "policy", "", "JSON policy config (default: %SKYRIM_TOOLS_HOME%\\gateway\\policy.json if present)")
	fs.StringVar(&opts.policyMode, "policy-mode", "", "override policy mode: guarded|strict|readonly|permissive")
	fs.BoolVar(&opts.lazyTools, "lazy-tools", false, "start sessions with only gateway_* tools until gateway_enable is called")
	fs.DurationVar(&opts.idle, "idle-exit", 30*time.Minute, "daemon exits after this long with no sessions and no backends")
	_ = fs.Parse(args)

	var err error
	switch cmd {
	case "":
		err = shim(opts)
	case "daemon":
		err = runDaemon(opts)
		if errors.Is(err, daemon.ErrAlreadyRunning) {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(0)
		}
	case "status":
		err = status(opts.pipeName)
	case "stop":
		err = stop(opts.pipeName)
	case "version":
		fmt.Println("skyrim-gateway", version)
	default:
		err = fmt.Errorf("unknown command %q (shim is the default; daemon, status, stop, version)", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "skyrim-gateway:", err)
		os.Exit(1)
	}
}

// ---------------------------------------------------------------------------------------------------- shim

func shim(opts cliOpts) error {
	if err := pipe.ValidateName(opts.pipeName); err != nil {
		return err
	}
	conn, err := pipe.Dial(opts.pipeName, 500*time.Millisecond)
	if err != nil {
		exe, exeErr := os.Executable()
		if exeErr != nil {
			return fmt.Errorf("locate executable: %w", exeErr)
		}
		args := []string{"daemon", "--pipe", opts.pipeName, "--idle-exit", opts.idle.String()}
		if opts.cfgPath != "" {
			args = append(args, "--config", opts.cfgPath)
		}
		if opts.policyPath != "" {
			args = append(args, "--policy", opts.policyPath)
		}
		if opts.policyMode != "" {
			args = append(args, "--policy-mode", opts.policyMode)
		}
		if opts.lazyTools {
			args = append(args, "--lazy-tools")
		}
		if err := spawnDaemon(exe, args); err != nil {
			return fmt.Errorf("start daemon: %w", err)
		}
		deadline := time.Now().Add(40 * time.Second)
		for {
			conn, err = pipe.Dial(opts.pipeName, 500*time.Millisecond)
			if err == nil {
				break
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("daemon did not open %s: %w (log: %s)", pipe.Path(opts.pipeName), err, logPath())
			}
			time.Sleep(150 * time.Millisecond)
		}
	}
	defer conn.Close()
	var once sync.Once
	done := make(chan struct{})
	finish := func() { once.Do(func() { close(done) }) }
	go func() { _, _ = io.Copy(conn, os.Stdin); finish() }()
	go func() { _, _ = io.Copy(os.Stdout, conn); finish() }()
	<-done
	return nil
}

// ---------------------------------------------------------------------------------------------------- daemon

func logPath() string {
	logPathOnce.Do(func() {
		cachedLogPath = filepath.Join(config.Home(winenv.Merged()), "gateway", "gateway.log")
	})
	return cachedLogPath
}

func openRotatingLog(p string) (*os.File, error) {
	if st, err := os.Stat(p); err == nil && st.Size() >= maxLogBytes {
		_ = os.Rename(p, p+".1")
	}
	return os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

func runDaemon(opts cliOpts) error {
	env := winenv.Merged()
	home := config.Home(env)
	cacheDir := filepath.Join(home, "gateway")
	repoDir, repoErr := config.RepoRoot(env)

	var specs []backend.Spec
	if opts.cfgPath != "" {
		s, err := config.LoadSpecs(opts.cfgPath)
		if err != nil {
			return err
		}
		specs = s
	} else {
		if repoErr != nil {
			return repoErr
		}
		specs = config.DefaultSpecs(repoDir)
	}
	if err := config.ValidateSpecs(specs); err != nil {
		return err
	}

	pcfg := policy.DefaultConfig(env, cacheDir)
	pFile := opts.policyPath
	if pFile == "" {
		cand := filepath.Join(cacheDir, "policy.json")
		if _, err := os.Stat(cand); err == nil {
			pFile = cand
		}
	}
	if pFile != "" {
		loaded, err := policy.LoadConfig(pFile, env, cacheDir)
		if err != nil {
			return err
		}
		pcfg = loaded
	}
	if opts.policyMode != "" {
		pcfg.Mode = policy.Mode(opts.policyMode)
	}
	if opts.lazyTools || winenv.Lookup(env, "SKYRIM_GATEWAY_LAZY_TOOLS") == "1" {
		pcfg.LazyTools = true
	}
	if err := pcfg.Validate(); err != nil {
		return err
	}

	lp := filepath.Join(cacheDir, "gateway.log")
	logger := log.New(os.Stderr, "", log.LstdFlags)
	if err := os.MkdirAll(filepath.Dir(lp), 0o755); err == nil {
		if f, err := openRotatingLog(lp); err == nil {
			defer f.Close()
			logger = log.New(io.MultiWriter(f, os.Stderr), "", log.LstdFlags)
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	err := daemon.Run(ctx, daemon.Options{
		PipeName: opts.pipeName,
		Specs:    specs,
		Env:      env,
		CacheDir: cacheDir,
		RepoDir:  repoDir,
		Policy:   &pcfg,
		IdleExit: opts.idle,
		Version:  version,
		Logger:   logger,
	})
	if err != nil && !errors.Is(err, daemon.ErrAlreadyRunning) {
		logger.Printf("daemon: %v", err)
	}
	return err
}

// ---------------------------------------------------------------------------------------------------- status / stop

func connectClient(name string) (*mcp.ClientSession, error) {
	conn, err := pipe.Dial(name, 2*time.Second)
	if err != nil {
		return nil, fmt.Errorf("no daemon on %s", pipe.Path(name))
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "skyrim-gateway-cli", Version: version}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return client.Connect(ctx, &mcp.IOTransport{Reader: conn, Writer: conn}, nil)
}

func callText(name, tool string, args map[string]any) (string, error) {
	cs, err := connectClient(name)
	if err != nil {
		return "", err
	}
	defer cs.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			b.WriteString(t.Text)
		}
	}
	if res.IsError {
		return "", errors.New(b.String())
	}
	return b.String(), nil
}

func status(name string) error {
	text, err := callText(name, "gateway_status", nil)
	if err != nil {
		return err
	}
	fmt.Println(text)
	return nil
}

func stop(name string) error {
	_, err := callText(name, "gateway_restart", map[string]any{"daemon": true})
	if err != nil {
		return err
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		conn, derr := pipe.Dial(name, 200*time.Millisecond)
		if derr != nil {
			fmt.Println("daemon stopped")
			return nil
		}
		_ = conn.Close()
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("daemon on %s did not exit within 10s", pipe.Path(name))
}
