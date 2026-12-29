# 12. Share the port settings with the init container

Date: 2026-12-29

## Status

Accepted

## Context

The init container redirected `eth0:8000` to `8080`, all hardcoded. Any other port or interface name needed a new image.

## Decision

The init container reads the same `PROXY_UPSTREAM_PORT` and `SERVER_PORT` variables as Vache. It matches every interface unless `INTERFACE` is set, and covers IPv6 when available.

## Consequences

- One set of variables for both containers, so the ports can't drift apart
- Safe to run again: existing rules are not duplicated
- Traffic from Vache to the app uses loopback, which `PREROUTING` does not touch
