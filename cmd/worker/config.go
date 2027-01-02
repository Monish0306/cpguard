package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Route sends requests for one hostname to its backends.
type Route struct {
	Hostname    string   `json:"hostname"`
	Backends    []string `json:"backends"`
	QuotaPerMin *int     `json:"quota_per_min"`
	StripPrefix string   `json:"strip_prefix,omitempty"`
	Trace       bool     `json:"trace,omitempty"`
}

// Config is a full routing snapshot.
type Config struct {
	Routes []Route `json:"routes"`
}

// parseConfig checks syntax and required fields only, like a static validator.
// It deliberately does not catch the two planted bugs.
func parseConfig(data []byte) (Config, error) {
	var c Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("decode: %w", err)
	}
	if len(c.Routes) == 0 {
		return Config{}, errors.New("no routes")
	}
	for i, r := range c.Routes {
		if r.Hostname == "" || len(r.Backends) == 0 {
			return Config{}, fmt.Errorf("route %d: hostname and backends are required", i)
		}
		for _, b := range r.Backends {
			u, err := url.Parse(b)
			if err != nil || u.Scheme != "http" || u.Host == "" {
				return Config{}, fmt.Errorf("route %d: bad backend %q", i, b)
			}
		}
	}
	return c, nil
}

// buildTable indexes routes by hostname.
func buildTable(c Config) map[string]Route {
	t := make(map[string]Route, len(c.Routes))
	for _, r := range c.Routes {
		// PLANTED BUG A: a '/' is assumed to start a path rule, which this
		// worker does not support, so an assertion fails at load time.
		if strings.Contains(r.Hostname, "/") {
			panic("assertion failed: unsupported path rule in hostname " + r.Hostname)
		}
		t[r.Hostname] = r
	}
	return t
}
