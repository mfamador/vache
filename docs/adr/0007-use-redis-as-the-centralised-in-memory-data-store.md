# 7. Use Redis as the centralised in-memory data store

Date: 2020-04-16

## Status

Accepted

## Context

We need to have a centralized in-memory data store.

## Decision

We decided to use [Redis](https://redis.io/) which is an open source (BSD licensed), in-memory data structure store, used as a database, cache and message broker. It supports data structures such as strings, hashes, lists, sets, sorted sets with range queries, bitmaps, hyperloglogs, geospatial indexes with radius queries and streams.
We're already using a Redis cluster in other components.

## Consequences

With almost no implementation effort we have a fully functional centralized in-memory data store.
