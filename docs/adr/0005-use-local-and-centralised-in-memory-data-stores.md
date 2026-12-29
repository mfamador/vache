# 5. Use local and centralised in-memory data stores

Date: 2020-04-16

## Status

Accepted

## Context

The responses needed to be cached.

## Decision

To increase the performance, and the odds for hitting the cache, we decided to use a local, and a centralised in-memory data store for caching the upstream services responses.

## Consequences

When a new cacheable request comes through the proxy we only access one time (before expiring the record TTL) the centralized cache (in a different host), and the consequent ones use already the local storage (same pod) improving the efficiency
