# 8. Allow to define which methods are cached

Date: 2020-04-16

## Status

Accepted, extended by [ADR 11](0011-do-not-cache-personal-responses.md)

## Context

We want to cache only the requests for some particular HTTP method.

## Decision

We decided to make configurable which requests are cacheable and which ones are not based on the HTTP method.

## Consequences

We now have a way to make the Vache generic enough to be configured differently on different APIs.
