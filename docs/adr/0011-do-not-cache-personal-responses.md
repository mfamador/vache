# 11. Do not cache personal responses

Date: 2026-12-29

## Status

Accepted

## Context

Only the method and path decided what was cached. If `Authorization` was not in the hashed headers, one user could get another user's response. `Set-Cookie`, `private` and `304` responses were cached too.

## Decision

- Skip requests with `Authorization` or `Cookie`, unless that header is part of the key
- Don't store responses with `Set-Cookie`, `Cache-Control: no-store / no-cache / private`, a `Vary` header outside the key, or status 206 / 304
- Hash the real URL together with the forwarded one, so a forged header can't poison another entry

## Consequences

- Lower hit ratio for authenticated APIs until the credential header is added to `cache.hash.headers`
- Not a full RFC 9111 cache: upstream `max-age` and conditional requests are not honoured
