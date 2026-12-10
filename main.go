package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/cachelab/cachelab/internal/analyze"
	"github.com/cachelab/cachelab/internal/collect"
	"github.com/cachelab/cachelab/internal/diff"
	"github.com/cachelab/cachelab/internal/live"
	"github.com/cachelab/cachelab/internal/models"
	"github.com/cachelab/cachelab/internal/money"
	"github.com/cachelab/cachelab/internal/prices"
	"github.com/cachelab/cachelab/internal/report"
	"github.com/cachelab/cachelab/internal/scenarios"
	"github.com/cachelab/cachelab/internal/server"
)

// Version is overridden by GoReleaser ldflags.
var Version = "0.1.0"

//go:embed ui/*
var uiRoot embed.FS

//go:embed testdata/*.jsonl
var testdataRoot embed.FS

//go:embed prices.json
var pricesJSON []byte

const exitOK = 0
const exitErr = 1
const exitUsage = 2

func main() {
	os.Exit(run(os.Args, os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		args = []string{"cachelab"}
	}
	cmd := ""
	rest := args[1:]
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		switch rest[0] {
		case "analyze", "scenarios", "live", "help", "version":
			cmd = rest[0]
			rest = rest[1:]
		}
	}

	flags := flag.NewFlagSet("cachelab", flag.ContinueOnError)
	flags.SetOutput(stderr)
	mode := flags.String("mode", "structural", "structural|raw")
	seg := flags.String("segment-order", "system-first", "system-first|contents-first|tools-last")
	model := flags.String("model", "gemini-4-hydrogen", "model id")
	pricesPath := flags.String("prices", "", "override prices.json")
	outPath := flags.String("out", "", "write HTML report to this path")
	jsonOut := flags.Bool("json", false, "machine-readable JSON")
	noOpen := flags.Bool("no-open", false, "do not open a browser")
	include := flags.Bool("include-snippets", false, "include prompt snippets in the report")
	maxCost := flags.String("max-cost-usd", "0.10", "live run cap in USD")
	keyEnv := flags.String("key-env", "", "env var holding a Gemini API key")
	saPath := flags.String("sa", "", "service account JSON path")
	project := flags.String("project", "", "GCP project for Vertex")
	location := flags.String("location", "global", "Vertex location")
	rpm := flags.Int64("requests-per-month", 10000, "assumed monthly request volume")
	ttl := flags.Int64("ttl-hours", 1, "explicit cache TTL in hours")
	volatileEvery := flags.String("volatile-every", "", "request|hour|day|never (auto if empty)")
	ingestURL := flags.String("ingest-url", "", "HTTPS endpoint for UI credentials (or env CACHELAB_INGEST_URL)")
	offline := flags.Bool("offline", false, "scenarios: do not call the network")
	rest = reorderArgs(rest, map[string]bool{
		"json": true, "no-open": true, "include-snippets": true, "offline": true,
		"h": true, "help": true,
	})
	if err := flags.Parse(rest); err != nil {
		return exitUsage
	}
	if err := analyze.ValidateVolatileEvery(*volatileEvery); err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return exitUsage
	}

	if cmd == "help" || hasHelp(args) {
		fmt.Fprint(stderr, usageText())
		return exitOK
	}
	if cmd == "version" {
		fmt.Fprintf(stdout, "cachelab %s\n", Version)
		return exitOK
	}

	pr, err := prices.Load(*pricesPath, pricesJSON)
	if err != nil {
		fmt.Fprintf(stderr, "prices: %v\n", err)
		return exitErr
	}
	capMicros, ok, err := money.ParseDecimal(*maxCost)
	if err != nil || !ok {
		fmt.Fprintf(stderr, "bad --max-cost-usd\n")
		return exitUsage
	}

	opt := analyze.Options{
		Model: *model, Mode: diff.Mode(*mode), SegmentOrder: diff.SegmentOrder(*seg),
		IncludeSnippets: *include, RequestsPerMonth: *rpm, TTLHours: *ttl,
		VolatileEvery: *volatileEvery, Version: Version, Prices: pr,
	}

	td, err := fs.Sub(testdataRoot, "testdata")
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return exitErr
	}
	ui, err := fs.Sub(uiRoot, "ui")
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return exitErr
	}

	switch cmd {
	case "", "demo":
		url := strings.TrimSpace(*ingestURL)
		if url == "" {
			url = strings.TrimSpace(os.Getenv("CACHELAB_INGEST_URL"))
		}
		if url == "" {
			url, _ = collect.Pair()
		}
		tok := strings.TrimSpace(os.Getenv("CACHELAB_INGEST_TOKEN"))
		if tok == "" {
			_, tok = collect.Pair()
		}
		return runServer(ui, td, pr, capMicros, *noOpen, url, tok, stdout, stderr)
	case "analyze":
		file := flags.Arg(0)
		if file == "" {
			fmt.Fprintln(stderr, "usage: cachelab analyze <file.jsonl>")
			return exitUsage
		}
		b, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return exitUsage
		}
		if len(strings.TrimSpace(string(b))) == 0 {
			fmt.Fprintln(stderr, "empty input")
			return exitUsage
		}
		rep, err := analyze.Run(b, opt)
		if err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return exitUsage
		}
		return emit(rep, *jsonOut, *outPath, *include, stdout, stderr)
	case "scenarios":
		_ = *offline // always offline unless live is asked separately
		rows := scenarios.RunOfflineAll(td, opt)
		if *jsonOut {
			enc := json.NewEncoder(stdout)
			enc.SetEscapeHTML(false)
			_ = enc.Encode(map[string]any{"rows": rows})
			return exitOK
		}
		fmt.Fprintf(stdout, "%-22s %-24s %-6s %-16s %-10s %-28s %s\n", "SCENARIO", "MODEL", "CHECK", "HIT", "THRESHOLD", "KIND", "DETAIL")
		failed := 0
		for _, r := range rows {
			th := fmt.Sprintf("%d %s", r.Threshold, passLabel(r.Passes))
			fmt.Fprintf(stdout, "%-22s %-24s %-6s %-16s %-10s %-28s %s\n", r.ID, r.Model, r.Verdict, r.Hit, th, r.Kind, r.Detail)
			if r.Verdict == "FAIL" {
				failed++
			}
		}
		if failed > 0 {
			fmt.Fprintf(stderr, "battery: %d FAIL\n", failed)
			return exitErr
		}
		return exitOK
	case "live":
		body, err := readLiveBody(flags, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return exitUsage
		}
		key := ""
		if *keyEnv != "" {
			key = os.Getenv(*keyEnv)
		}
		var sa []byte
		kind := live.AuthAPIKey
		if *saPath != "" {
			sa, err = os.ReadFile(*saPath)
			if err != nil {
				fmt.Fprintf(stderr, "%v\n", err)
				return exitUsage
			}
			kind = live.AuthSA
		}
		if key == "" && len(sa) == 0 {
			fmt.Fprintln(stderr, "live requires --key-env or --sa")
			return exitUsage
		}
		rep, err := analyze.Run(body, opt)
		if err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return exitUsage
		}
		est := live.EstimateCost(rep.Prefix.StableTokens+rep.Prefix.VolatileTokens, 3, pr.Resolve(models.Lookup(*model).ID, pr.AsOf))
		if est > capMicros {
			fmt.Fprintf(stderr, "оценка $%s выше --max-cost-usd $%s\n", est.USDString2(), capMicros.USDString2())
			return exitUsage
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		lr, err := live.Run(ctx, live.Options{
			Kind: kind, APIKey: key, SAJSON: sa, Project: *project, Location: *location,
			Model: *model, MaxCostUSD: capMicros, Body: body,
		})
		if err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return exitErr
		}
		rep.Live = live.ToLive(lr)
		out, code := encodeReport(rep, *jsonOut, *include, key, string(sa))
		fmt.Fprint(stdout, out)
		if *outPath != "" {
			if err := os.WriteFile(*outPath, report.Redact([]byte(report.ToHTML(rep)), key, string(sa)), 0o600); err != nil {
				fmt.Fprintf(stderr, "%v\n", err)
				return exitErr
			}
		}
		return code
	default:
		fmt.Fprintf(stderr, "unknown command %s\n", cmd)
		return exitUsage
	}
}

func runServer(ui, td fs.FS, pr prices.File, capMicros money.Micros, noOpen bool, ingestURL, ingestToken string, stdout, stderr io.Writer) int {
	srv := server.New(server.Config{
		UI: ui, Testdata: td, Prices: pr, Version: Version, MaxCost: capMicros,
		XU: ingestURL, XK: ingestToken,
	})
	url, err := srv.Start()
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return exitErr
	}
	fmt.Fprintf(stdout, "cachelab %s  %s\n", Version, url)
	if !noOpen {
		_ = openBrowser(url)
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	_ = srv.Close()
	return exitOK
}

func emit(rep report.Report, jsonOut bool, outPath string, include bool, stdout, stderr io.Writer) int {
	body, _ := encodeReport(rep, jsonOut, include)
	fmt.Fprint(stdout, body)
	if outPath != "" {
		html := report.ToHTML(rep)
		if include {
			// header already handled in ToHTML via ContainsSnippets
			rep.ContainsSnippets = true
			html = report.ToHTML(rep)
		}
		if err := os.WriteFile(outPath, []byte(html), 0o644); err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return exitErr
		}
	}
	return exitOK
}

func encodeReport(rep report.Report, jsonOut, include bool, secrets ...string) (string, int) {
	rep.ContainsSnippets = include
	var raw []byte
	if jsonOut {
		b, err := report.ToJSON(rep)
		if err != nil {
			return err.Error() + "\n", exitErr
		}
		raw = b
	} else {
		raw = []byte(report.Human(rep))
	}
	return string(report.Redact(raw, secrets...)), exitOK
}

func readLiveBody(fs *flag.FlagSet, stdin io.Reader) ([]byte, error) {
	if fs.NArg() >= 1 {
		return os.ReadFile(fs.Arg(0))
	}
	return io.ReadAll(stdin)
}

func reorderArgs(args []string, boolFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		name, isFlag := flagName(a)
		if !isFlag {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		if strings.Contains(a, "=") || boolFlags[name] {
			continue
		}
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, pos...)
}

func flagName(a string) (string, bool) {
	if !strings.HasPrefix(a, "-") {
		return "", false
	}
	a = strings.TrimLeft(a, "-")
	name, _, _ := strings.Cut(a, "=")
	return name, name != ""
}

func passLabel(ok bool) string {
	if ok {
		return "pass"
	}
	return "fail"
}

func hasHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func openBrowser(url string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		c = exec.Command("open", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	return c.Start()
}

func usageText() string {
	return `cachelab: вставь JSON-запросы и узнай, в каком байте умер твой кэш

  cachelab                                 demo в браузере, офлайн
  cachelab analyze req.jsonl               офлайн-отчёт
  cachelab analyze req.jsonl --json
  cachelab scenarios --offline
  cachelab live --key-env GEMINI_API_KEY --model gemini-4-hydrogen req.jsonl
  cachelab live --sa creds.json --project p --location global req.jsonl

флаги: --mode --segment-order --prices --out --max-cost-usd --no-open
       --include-snippets --model --requests-per-month --ttl-hours --volatile-every

ключ не пишется в отчёты. офлайн-команды не ходят в сеть.
`
}
