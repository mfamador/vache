# 9. Allow to add exceptions to skip caching

Date: 2020-04-16

## Status

Accepted

## Context

We don't want to cache every request from the allowed methods, for instance the `GET /metrics` and `GET /healthz` endpoints.

## Decision

We add exceptions to the configuration for those requests that even using the cacheable methods we don't want to cache, for example the endpoints for `metrics` and the ones for `health` probes.

## Consequences

We now have a way to make the Vache generic enough to be configured differently on different APIs.
