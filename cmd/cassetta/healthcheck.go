package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/tilnp/cassetta/internal/config"
)

// healthcheckTimeout stays inside the Dockerfile's HEALTHCHECK --timeout.
const healthcheckTimeout = 3 * time.Second

// healthcheck calls /readyz on the local listener: exit 0 when it answers 200, else 1. The distroless image has no
// shell or curl, so the Docker HEALTHCHECK runs this (ADR-0021).
func healthcheck(stderr io.Writer) int {
	cfg, err := config.Load(config.OSSource())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta: invalid configuration:\n%v\n", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), healthcheckTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, readyzURL(cfg.ListenAddr), nil)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "healthcheck: %v\n", err)
		return 1
	}
	client := &http.Client{
		Transport:     &http.Transport{Proxy: nil}, // never through a proxy from the environment
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "healthcheck: %v\n", errors.Unwrap(err))
		return 1
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = fmt.Fprintf(stderr, "healthcheck: /readyz answered %d\n", resp.StatusCode)
		return 1
	}
	return 0
}

// readyzURL turns the listen address into a URL on this host: a wildcard host is dialled on loopback.
func readyzURL(listenAddr string) string {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "http://" + listenAddr + "/readyz" // config.Load has validated it; unreachable
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	// url.URL escapes the host: an IPv6 zone's '%' must be "%25" in a URL.
	return (&url.URL{Scheme: "http", Host: net.JoinHostPort(host, port), Path: "/readyz"}).String()
}
