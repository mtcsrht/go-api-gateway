package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Labels are the container label keys used for service discovery.
type Labels struct {
	Enable string // e.g. reverse-proxy=true
	Route  string // e.g. reverse-proxy.route=/auth-api
	Port   string // e.g. reverse-proxy.port=8080
}

type Server struct {
	Addr              string // gateway listen address
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	MaxHeaderBytes    int
	TLSCert           string
	TLSKey            string
}

type Config struct {
	Server Server
	Labels Labels
}

// Load reads config from env vars, falling back to defaults.
// A .env file in the working dir is loaded first if present; real env vars win over it.
// Returns an error if a value is set but can't be parsed.
func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("config: .env: %w", err)
	}

	var errs []error
	dur := func(key string, def time.Duration) time.Duration {
		v := env(key, "")
		if v == "" {
			return def
		}
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s: invalid duration %q", key, v))
			return def
		}
		return d
	}
	num := func(key string, def int) int {
		v := env(key, "")
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("%s: invalid number %q", key, v))
			return def
		}
		return n
	}

	cfg := Config{
		Server: Server{
			Addr:              env("GATEWAY_ADDR", ":8080"),
			ReadHeaderTimeout: dur("GATEWAY_READ_HEADER_TIMEOUT", 5*time.Second),
			ReadTimeout:       dur("GATEWAY_READ_TIMEOUT", 30*time.Second),
			WriteTimeout:      dur("GATEWAY_WRITE_TIMEOUT", 35*time.Second),
			IdleTimeout:       dur("GATEWAY_IDLE_TIMEOUT", 80*time.Second),
			MaxHeaderBytes:    num("GATEWAY_MAX_HEADER_BYTES", 1<<20),
			TLSCert:           env("GATEWAY_TLS_CERT", ""),
			TLSKey:            env("GATEWAY_TLS_KEY", ""),
		},
		Labels: Labels{
			Enable: env("GATEWAY_LABEL_ENABLE", "reverse-proxy"),
			Route:  env("GATEWAY_LABEL_ROUTE", "reverse-proxy.route"),
			Port:   env("GATEWAY_LABEL_PORT", "reverse-proxy.port"),
		},
	}

	if (cfg.Server.TLSCert == "") != (cfg.Server.TLSKey == "") {
		errs = append(errs, errors.New("GATEWAY_TLS_CERT and GATEWAY_TLS_KEY must be set together"))
	}
	if len(errs) > 0 {
		return Config{}, fmt.Errorf("config: %v", errs)
	}
	return cfg, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}
