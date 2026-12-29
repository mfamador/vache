# 2. Use a Standard Go Project Layout

Date: 2020-04-16

## Status

Amended by [ADR 10](0010-use-the-standard-library-for-http.md): still `cmd` and `internal`, without the hexagonal layers

## Context

We needed to find a way to structure our code.

## Decision

We decided to follow the guidelines in [Standard Go Project Layout](https://github.com/golang-standards/project-layout) and implement the services based on the Hexagonal Architecture.

## Consequences

We now have a common structure for all of our golang projects which increases the readability and improves its maintainability.
