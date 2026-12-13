// Package config loads the optional, gitignored configuration that the Go
// server and the Svelte dev tooling share, so the port and host literals live in
// one place instead of being repeated in Go, Vite, Playwright, the Makefile and
// the docs.
//
// Two files are read from a project root and both are optional. They are named
// with a ctxforge. prefix so they never collide with a project's own config.json
// or .env:
//
//   - ctxforge.config.json — non-secret settings shared by every process. When
//     it is absent the built-in defaults are used, so a clean checkout and CI
//     behave exactly as before.
//   - ctxforge.env — secrets and overrides for the services the user configures
//     (tracker tokens, the Ollama URL). Real environment variables always win
//     over the file.
//
// `ctxforge init` writes both from the bundled templates (Scaffold) so a project
// starts with a ready-to-edit configuration; Load and LoadEnvFile read them.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// FileName is the shared configuration file at a project root.
	FileName = "ctxforge.config.json"
	// EnvFileName is the optional dotenv file at a project root.
	EnvFileName = "ctxforge.env"
)

// Config is the shared, non-secret runtime configuration. It is intentionally
// small: only the values that the Go server and the Svelte dev tooling must
// agree on. Secrets never belong here; they live in ctxforge.env.
type Config struct {
	Host    string `json:"host"`
	Port    int    `json:"port"`
	WebPort int    `json:"webPort"`
	E2EPort int    `json:"e2ePort"`
}

// Defaults are the values used when ctxforge.config.json is absent or omits a
// field.
func Defaults() Config {
	return Config{
		Host:    "127.0.0.1",
		Port:    7717,
		WebPort: 5173,
		E2EPort: 7718,
	}
}

// Load reads <root>/ctxforge.config.json over Defaults. A missing file is not
// an error; a malformed file is, so a typo fails loudly instead of silently
// reverting to the defaults. Present-but-invalid fields (an empty host, an
// out-of-range port) fall back to their default.
func Load(root string) (Config, error) {
	cfg := Defaults()
	data, err := os.ReadFile(filepath.Join(root, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Defaults(), fmt.Errorf("%s: %w", FileName, err)
	}
	return cfg.normalized(), nil
}

func (c Config) normalized() Config {
	d := Defaults()
	if strings.TrimSpace(c.Host) == "" {
		c.Host = d.Host
	}
	if !validPort(c.Port) {
		c.Port = d.Port
	}
	if !validPort(c.WebPort) {
		c.WebPort = d.WebPort
	}
	if !validPort(c.E2EPort) {
		c.E2EPort = d.E2EPort
	}
	return c
}

func validPort(p int) bool { return p >= 1 && p <= 65535 }

// BaseURL is the URL clients use to reach the HTTP server. A wildcard bind
// address is rewritten to loopback, which is what a local client can dial.
func (c Config) BaseURL() string {
	host := c.Host
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(c.Port))
}

// LoadEnvFile reads simple KEY=VALUE lines from <root>/ctxforge.env and sets
// each key that is not already present in the process environment. It is
// best-effort: a missing file is ignored and a malformed line is skipped, so it
// can never make a command fail. An environment variable that is already set (a
// real shell export, CI, or a test) always wins over the file.
func LoadEnvFile(root string) {
	data, err := os.ReadFile(filepath.Join(root, EnvFileName))
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := parseEnvLine(line)
		if !ok {
			continue
		}
		if _, present := os.LookupEnv(key); present {
			continue
		}
		_ = os.Setenv(key, value)
	}
}

func parseEnvLine(line string) (key, value string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	eq := strings.IndexByte(line, '=')
	if eq <= 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:eq])
	if !validEnvKey(key) {
		return "", "", false
	}
	value = strings.TrimSpace(line[eq+1:])
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
	}
	return key, value, true
}

func validEnvKey(key string) bool {
	if key == "" {
		return false
	}
	for i, r := range key {
		switch {
		case r == '_':
		case r >= 'A' && r <= 'Z':
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}
