# 6. Use Ristretto cache library as the local in-memory data store

Date: 2020-04-16

## Status

Accepted

## Context

We need to have a local in-memory data store.

## Decision

We decided to use [Ristretto](https://github.com/dgraph-io/ristretto) which is a fast, concurrent cache library built with a focus on performance and correctness.
Its main features:
- High Hit Ratios
- Eviction: SampledLFU - on par with exact LRU and better performance on Search and Database traces.
- Admission: TinyLFU - extra performance with little memory overhead (12 bits per counter).
- Fast Throughput - use a variety of techniques for managing contention, and the result is excellent throughput.
- Cost-Based Eviction - any large new item deemed valuable can evict multiple smaller items (cost could be anything).
- Fully Concurrent - we can use as many goroutines as we want with little throughput degradation.
- Metrics - optional performance metrics for throughput, hit ratios, and other stats.
- Simple API

## Consequences

With almost no implementation effort we have a fully functional local in-memory data store.
