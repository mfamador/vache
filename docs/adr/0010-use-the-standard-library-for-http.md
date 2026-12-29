# 10. Use the standard library for HTTP

Date: 2026-12-29

## Status

Accepted

## Context

Vache used Echo for one catch-all route and its proxy middleware, plus an unmaintained Echo plugin for metrics. Go's `httputil.ReverseProxy` and `log/slog` now cover the same ground.

## Decision

Use `net/http`, `httputil.ReverseProxy` and `log/slog`. Replaces Echo ([ADR 4](0004-use-echo-as-a-reverse-proxy.md)) and zerolog. Packages follow what they do: `cache`, `proxy`, `server`, `config`.

## Consequences

- Far fewer dependencies to update
- Metrics are renamed: `vache_request_duration_seconds` replaces the `echo_*` ones
- Log fields changed
