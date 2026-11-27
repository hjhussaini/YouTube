// Command cli starts the interactive YouTube CLI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	grpcadapter "github.com/SaaS/YouTube/cli/internal/adapter/grpc"
	"github.com/SaaS/YouTube/cli/internal/adapter/history"
	"github.com/SaaS/YouTube/cli/internal/adapter/session"
	"github.com/SaaS/YouTube/cli/internal/adapter/terminal"
	"github.com/SaaS/YouTube/cli/internal/app"
	"github.com/SaaS/YouTube/cli/internal/config"
)

const version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))

	flags := flag.NewFlagSet("cli", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	configPath := flags.String("config", "", "configuration file path")
	flags.String("gateway-address", "", "API gateway address (host:port)")
	flags.Bool("gateway-tls", true, "use TLS when connecting to the gateway")
	flags.String("gateway-ca-file", "", "custom TLS CA certificate file")
	flags.Duration("connect-timeout", 0, "gateway dial timeout")
	flags.Duration("request-timeout", 0, "gateway request timeout")
	flags.String("session-path", "", "session file path")
	flags.String("history-path", "", "history file path")
	flags.Bool("history-enabled", true, "enable local transcript history")
	flags.String("theme", "", "display theme")
	flags.Bool("raw", false, "show raw gateway responses")
	showVersion := flags.Bool("version", false, "print version and exit")

	if err := flags.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	if *showVersion {
		fmt.Println("youtube-cli " + version)
		return 0
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		logger.Error("configuration error", "error", err.Error())
		return 1
	}
	cfg = cfg.Apply(loadOverrides(flags))
	if err := cfg.Validate(); err != nil {
		logger.Error("configuration error", "error", err.Error())
		return 1
	}

	gatewayClient, err := grpcadapter.New(context.Background(), grpcadapter.Options{
		Address:        cfg.GatewayAddress,
		TLS:            cfg.GatewayTLS,
		CAFile:         cfg.TLSCAFile,
		ConnectTimeout: cfg.ConnectTimeout,
		RequestTimeout: cfg.RequestTimeout,
	})
	if err != nil {
		logger.Error("gateway error", "error", err.Error(), "address", cfg.GatewayAddress)
		return app.ExitCode(err)
	}
	defer func() {
		if err := gatewayClient.Close(); err != nil {
			logger.Error("gateway close error", "error", err.Error())
		}
	}()

	output := terminal.New(os.Stdin, os.Stdout)
	deps := app.Dependencies{
		Gateway:       gatewayClient,
		Sessions:      session.New(cfg.SessionPath),
		Input:         output,
		Output:        output,
		GatewayTarget: cfg.GatewayAddress,
		AppVersion:    version,
		RawOutput:     cfg.RawOutput,
	}
	if cfg.HistoryEnabled {
		deps.History = history.New(cfg.HistoryPath)
	}

	cli := app.New(deps)

	err = cli.Run(context.Background())
	if err != nil && !app.IsExpectedExit(err) {
		logger.Error("cli error", "error", err.Error())
	}
	return app.ExitCode(err)
}

func loadConfig(path string) (config.Config, error) {
	if path != "" {
		return config.LoadFrom(path)
	}
	return config.Load()
}

func loadOverrides(flags *flag.FlagSet) config.Overrides {
	overrides := config.Overrides{}
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) {
		set[f.Name] = true
	})

	address := flags.Lookup("gateway-address").Value.String()
	gatewayTLS := flags.Lookup("gateway-tls").Value.String()
	caFile := flags.Lookup("gateway-ca-file").Value.String()
	connectTimeout := durationValue(flags, "connect-timeout")
	requestTimeout := durationValue(flags, "request-timeout")
	sessionPath := flags.Lookup("session-path").Value.String()
	historyPath := flags.Lookup("history-path").Value.String()
	historyEnabled := flags.Lookup("history-enabled").Value.String() == "true"
	theme := flags.Lookup("theme").Value.String()
	raw := flags.Lookup("raw").Value.String() == "true"

	if set["gateway-address"] {
		overrides.GatewayAddress = &address
	}
	if set["gateway-tls"] {
		value := gatewayTLS == "true"
		overrides.GatewayTLS = &value
	}
	if set["gateway-ca-file"] {
		overrides.TLSCAFile = &caFile
	}
	if set["connect-timeout"] && connectTimeout > 0 {
		overrides.ConnectTimeout = &connectTimeout
	}
	if set["request-timeout"] && requestTimeout > 0 {
		overrides.RequestTimeout = &requestTimeout
	}
	if set["session-path"] {
		overrides.SessionPath = &sessionPath
	}
	if set["history-path"] {
		overrides.HistoryPath = &historyPath
	}
	if set["history-enabled"] {
		overrides.HistoryEnabled = &historyEnabled
	}
	if set["theme"] {
		overrides.Theme = &theme
	}
	if set["raw"] {
		overrides.RawOutput = &raw
	}
	return overrides
}

func durationValue(flags *flag.FlagSet, name string) time.Duration {
	value, err := time.ParseDuration(flags.Lookup(name).Value.String())
	if err != nil {
		return 0
	}
	return value
}
