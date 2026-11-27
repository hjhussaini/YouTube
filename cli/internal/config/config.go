// Package config loads CLI configuration from files, environment variables, and flags.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// ErrInvalidConfig indicates invalid CLI configuration.
var ErrInvalidConfig = errors.New("invalid configuration")

// Config is the CLI runtime configuration.
type Config struct {
	GatewayAddress string
	GatewayTLS     bool
	TLSCAFile      string
	ConnectTimeout time.Duration
	RequestTimeout time.Duration
	SessionPath    string
	HistoryPath    string
	HistoryEnabled bool
	Theme          string
	RawOutput      bool
}

// Overrides applies command-line values on top of loaded configuration.
type Overrides struct {
	GatewayAddress *string
	GatewayTLS     *bool
	TLSCAFile      *string
	ConnectTimeout *time.Duration
	RequestTimeout *time.Duration
	SessionPath    *string
	HistoryPath    *string
	HistoryEnabled *bool
	Theme          *string
	RawOutput      *bool
}

type fileConfig struct {
	Gateway struct {
		Address string `json:"address"`
		TLS     *bool  `json:"tls"`
		CAFile  string `json:"ca_file"`
	} `json:"gateway"`
	Timeouts struct {
		Connect string `json:"connect"`
		Request string `json:"request"`
	} `json:"timeouts"`
	Session struct {
		Path string `json:"path"`
	} `json:"session"`
	History struct {
		Path    string `json:"path"`
		Enabled *bool  `json:"enabled"`
	} `json:"history"`
	UI struct {
		Theme     string `json:"theme"`
		RawOutput *bool  `json:"raw_output"`
	} `json:"ui"`
}

// Load reads configuration from a file and environment variables.
func Load() (Config, error) {
	base, err := defaultStateDir()
	if err != nil {
		return Config{}, err
	}
	return LoadFrom(configFilePath(base))
}

// LoadFrom reads configuration from path and then environment variables.
func LoadFrom(path string) (Config, error) {
	base, err := defaultStateDir()
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		GatewayTLS:     true,
		ConnectTimeout: 5 * time.Second,
		RequestTimeout: 30 * time.Second,
		SessionPath:    filepath.Join(base, "session.json"),
		HistoryPath:    filepath.Join(base, "history.jsonl"),
		HistoryEnabled: true,
		Theme:          "dark",
	}

	data, err := os.ReadFile(path)
	if err == nil {
		var fromFile fileConfig
		if err := json.Unmarshal(data, &fromFile); err != nil {
			return Config{}, fmt.Errorf("%w: decode config file: %w", ErrInvalidConfig, err)
		}
		cfg = applyFile(cfg, fromFile)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("%w: read config file: %w", ErrInvalidConfig, err)
	}

	if err := applyEnvironment(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks required configuration values.
func (c Config) Validate() error {
	if c.GatewayAddress == "" {
		return fmt.Errorf("%w: gateway address is required (CLI_GATEWAY_ADDRESS or --gateway-address)", ErrInvalidConfig)
	}
	if c.ConnectTimeout <= 0 || c.RequestTimeout <= 0 {
		return fmt.Errorf("%w: timeouts must be positive", ErrInvalidConfig)
	}
	if c.SessionPath == "" {
		return fmt.Errorf("%w: session path is required", ErrInvalidConfig)
	}
	if c.HistoryEnabled && c.HistoryPath == "" {
		return fmt.Errorf("%w: history path is required when history is enabled", ErrInvalidConfig)
	}
	if c.GatewayTLS && c.TLSCAFile != "" {
		if _, err := os.Stat(c.TLSCAFile); err != nil {
			return fmt.Errorf("%w: TLS CA file: %w", ErrInvalidConfig, err)
		}
	}
	return nil
}

// Apply returns a copy of cfg with non-nil overrides applied.
func (c Config) Apply(overrides Overrides) Config {
	if overrides.GatewayAddress != nil {
		c.GatewayAddress = *overrides.GatewayAddress
	}
	if overrides.GatewayTLS != nil {
		c.GatewayTLS = *overrides.GatewayTLS
	}
	if overrides.TLSCAFile != nil {
		c.TLSCAFile = *overrides.TLSCAFile
	}
	if overrides.ConnectTimeout != nil {
		c.ConnectTimeout = *overrides.ConnectTimeout
	}
	if overrides.RequestTimeout != nil {
		c.RequestTimeout = *overrides.RequestTimeout
	}
	if overrides.SessionPath != nil {
		c.SessionPath = *overrides.SessionPath
	}
	if overrides.HistoryPath != nil {
		c.HistoryPath = *overrides.HistoryPath
	}
	if overrides.HistoryEnabled != nil {
		c.HistoryEnabled = *overrides.HistoryEnabled
	}
	if overrides.Theme != nil {
		c.Theme = *overrides.Theme
	}
	if overrides.RawOutput != nil {
		c.RawOutput = *overrides.RawOutput
	}
	return c
}

func applyFile(cfg Config, fromFile fileConfig) Config {
	if fromFile.Gateway.Address != "" {
		cfg.GatewayAddress = fromFile.Gateway.Address
	}
	if fromFile.Gateway.TLS != nil {
		cfg.GatewayTLS = *fromFile.Gateway.TLS
	}
	if fromFile.Gateway.CAFile != "" {
		cfg.TLSCAFile = fromFile.Gateway.CAFile
	}
	if fromFile.Timeouts.Connect != "" {
		if parsed, err := time.ParseDuration(fromFile.Timeouts.Connect); err == nil {
			cfg.ConnectTimeout = parsed
		}
	}
	if fromFile.Timeouts.Request != "" {
		if parsed, err := time.ParseDuration(fromFile.Timeouts.Request); err == nil {
			cfg.RequestTimeout = parsed
		}
	}
	if fromFile.Session.Path != "" {
		cfg.SessionPath = fromFile.Session.Path
	}
	if fromFile.History.Path != "" {
		cfg.HistoryPath = fromFile.History.Path
	}
	if fromFile.History.Enabled != nil {
		cfg.HistoryEnabled = *fromFile.History.Enabled
	}
	if fromFile.UI.Theme != "" {
		cfg.Theme = fromFile.UI.Theme
	}
	if fromFile.UI.RawOutput != nil {
		cfg.RawOutput = *fromFile.UI.RawOutput
	}
	return cfg
}

func applyEnvironment(cfg *Config) error {
	if value, ok := os.LookupEnv("CLI_GATEWAY_ADDRESS"); ok && value != "" {
		cfg.GatewayAddress = value
	}
	if value, ok := os.LookupEnv("CLI_GATEWAY_TLS"); ok {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("%w: CLI_GATEWAY_TLS: %w", ErrInvalidConfig, err)
		}
		cfg.GatewayTLS = parsed
	}
	if value, ok := os.LookupEnv("CLI_GATEWAY_CA_FILE"); ok && value != "" {
		cfg.TLSCAFile = value
	}
	if value, ok := os.LookupEnv("CLI_CONNECT_TIMEOUT"); ok {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed <= 0 {
			return fmt.Errorf("%w: CLI_CONNECT_TIMEOUT must be positive", ErrInvalidConfig)
		}
		cfg.ConnectTimeout = parsed
	}
	if value, ok := os.LookupEnv("CLI_REQUEST_TIMEOUT"); ok {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed <= 0 {
			return fmt.Errorf("%w: CLI_REQUEST_TIMEOUT must be positive", ErrInvalidConfig)
		}
		cfg.RequestTimeout = parsed
	}
	if value, ok := os.LookupEnv("CLI_SESSION_PATH"); ok && value != "" {
		cfg.SessionPath = value
	}
	if value, ok := os.LookupEnv("CLI_HISTORY_PATH"); ok && value != "" {
		cfg.HistoryPath = value
	}
	if value, ok := os.LookupEnv("CLI_HISTORY_ENABLED"); ok {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("%w: CLI_HISTORY_ENABLED: %w", ErrInvalidConfig, err)
		}
		cfg.HistoryEnabled = parsed
	}
	if value, ok := os.LookupEnv("CLI_UI_THEME"); ok && value != "" {
		cfg.Theme = value
	}
	if value, ok := os.LookupEnv("CLI_RAW_OUTPUT"); ok {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("%w: CLI_RAW_OUTPUT: %w", ErrInvalidConfig, err)
		}
		cfg.RawOutput = parsed
	}
	return nil
}

func configFilePath(base string) string {
	if value, ok := os.LookupEnv("CLI_CONFIG_FILE"); ok && value != "" {
		return value
	}
	return filepath.Join(base, "config.json")
}

func defaultStateDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("%w: user config directory: %w", ErrInvalidConfig, err)
	}
	return filepath.Join(dir, "youtube-cli"), nil
}
