# 3. Create a k8s init container to redirect traffic to proxy

Date: 2020-04-16

## Status

Amended by [ADR 12](0012-share-the-port-settings-with-the-init-container.md)

## Context

We need a way to intercept the requests destined to the API in the sidecar proxy.

## Decision

When used in Kubernetes as a sidecar, an init container is created that diverts the traffic from the API container port to the reverse proxy port.
We're using `iptables` to perform the interface redirection.

## Consequences

We might have a slight performance degradation with this solution.

NOTE: We might consider in the future to choose the correct ports in the deployment helm chart template.
