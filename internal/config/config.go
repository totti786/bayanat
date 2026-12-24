// Package config reads settings from the environment. Everything has a working
// default: an empty environment runs the app on port 3000 with its data in
// ./data.
package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config is the running configuration.
type Config struct {
	Database  string // path to the SQLite file
	Port      string
	Origin    string // public address, such as https://invoice.example.com
	Secret    string // signs sessions and share links
	CronKey   string // lets an outside scheduler trigger recurring invoices
	SMTP      SMTP
	SentryDSN string
	Signups   bool // whether strangers can create accounts
	ProxyHops int  // reverse proxies in front of the app
	Backups   int  // daily backups to keep, 0 for none
}

// SMTP is the outgoing mail server.
type SMTP struct {
	Host, Port, User, Pass, From string
	TLS                          bool // TLS from the first byte, usually port 465
}

// Secrets that were only ever examples.
var examples = []string{"dev-secret-change-me", "change-me-to-a-long-random-string", "change-me", "dev-cron-key"}

// Load reads the environment, and a .env file in the working directory for
// anything the environment leaves unset.
func Load() Config {
	loadDotEnv(".env")
	c := Config{
		Database:  strings.TrimPrefix(env("DATABASE_URL", "file:data/bayanat.db"), "file:"),
		Port:      env("PORT", "3000"),
		Origin:    strings.TrimRight(env("APP_ORIGIN", ""), "/"),
		Secret:    secret("SESSION_SECRET"),
		CronKey:   secret("CRON_KEY"),
		SentryDSN: env("SENTRY_DSN", ""),
		Signups:   !off(env("SIGNUPS", "on")),
		ProxyHops: number("PROXY_HOPS", 1),
		Backups:   number("BACKUPS", 7),
		SMTP: SMTP{
			Host: env("SMTP_HOST", ""), Port: env("SMTP_PORT", "587"), User: env("SMTP_USER", ""), Pass: os.Getenv("SMTP_PASS"),
			From: env("SMTP_FROM", "Bayanat <no-reply@bayanat.app>"), TLS: env("SMTP_SECURE", "") == "true",
		},
	}
	c.Database, _, _ = strings.Cut(c.Database, "?")
	return c
}

// DataDir is where the database lives, and the backups beside it.
func (c Config) DataDir() string { return filepath.Dir(c.Database) }

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func secret(key string) string {
	v := env(key, "")
	for _, e := range examples {
		if v == e {
			return ""
		}
	}
	return v
}

func number(key string, fallback int) int {
	if n, err := strconv.Atoi(env(key, "")); err == nil && n >= 0 {
		return n
	}
	return fallback
}

func off(v string) bool {
	switch strings.ToLower(v) {
	case "off", "false", "0", "no", "closed":
		return true
	}
	return false
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		k = strings.TrimSpace(strings.TrimPrefix(k, "export "))
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}
