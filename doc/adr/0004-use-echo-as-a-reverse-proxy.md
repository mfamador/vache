# 4. Use Echo as a reverse proxy

Date: 2020-04-16

## Status

Accepted

## Context

We needed to have a reverse proxy to forward the incoming requests to the upstream services.

## Decision

We decided to use [Echo web framework](https://echo.labstack.com/).

## Consequences

We've already used Echo in another Go projects so the team is familiar and has relevant experience with it.
There's now a reverse proxy in place without much implementation effort.
