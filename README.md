<img src="assets/icon.png" alt="Vache logo" width="200">

# Vache

[![CI](https://github.com/mfamador/vache/actions/workflows/ci.yaml/badge.svg)](https://github.com/mfamador/vache/actions/workflows/ci.yaml)

**V**rummmm REST C**ache**: a small caching reverse proxy for HTTP APIs. Responses are kept in local memory and, optionally, in a shared Redis.

Run it as a [Kubernetes sidecar](#kubernetes-sidecar), with no change to the app, or as a [standalone proxy](#standalone) in front of any API.

## Quick start

Cache an API on port 8000 of your machine:

```sh
make docker
docker network create vache
docker run -d --rm --name vache-redis --network vache redis
docker run -d --rm --name vache --network vache -p 8080:8080 \
  --add-host host.docker.internal:host-gateway \
  -e CACHE_REDIS_HOST=vache-redis \
  -e PROXY_UPSTREAM_HOST=host.docker.internal \
  -e PROXY_UPSTREAM_PORT=8000 \
  ghcr.io/mfamador/vache:dev
```

```sh
curl -i http://localhost:8080/some/path   # X-Vache: miss
curl -i http://localhost:8080/some/path   # X-Vache: hit
```

`X-Vache` is `hit`, `miss` or `skipped` (not cacheable). On Linux, the API must listen on `0.0.0.0`, not only on `127.0.0.1`.

Clean up:

```sh
docker stop vache vache-redis && docker network rm vache
```

## Kubernetes sidecar

![Sidecar diagram](assets/sidecar.png)

An init container redirects the app's port to Vache, which calls the app over loopback. Services and probes stay as they are.

Create the config from [`configs/config.yaml`](configs/config.yaml). Set `cache.redis` to your Redis, or remove it to use local memory only:

```sh
kubectl create configmap vache-config --from-file=config.yaml=configs/config.yaml
```

Then add both containers to the pod, with the same two ports. `<version>` is a [release](https://github.com/mfamador/vache/tags) without the `v`:

```yaml
spec:
  initContainers:
    - name: vache-init
      image: ghcr.io/mfamador/vache-init:<version>
      env: &ports
        - {name: PROXY_UPSTREAM_PORT, value: "8000"} # the app's port
        - {name: SERVER_PORT, value: "8080"}         # Vache's port
      securityContext: # iptables needs root
        runAsUser: 0
        runAsNonRoot: false
        capabilities: {add: [NET_ADMIN]}
  containers:
    - name: vache
      image: ghcr.io/mfamador/vache:<version>
      env: *ports
      volumeMounts:
        - {name: vache-config, mountPath: /app/config}
    - name: app
      image: my-app
      ports: [{containerPort: 8000}]
  volumes:
    - name: vache-config
      configMap: {name: vache-config}
```

The redirect covers every network interface; set `INTERFACE` on the init container to limit it to one. The app must also listen on `127.0.0.1`.

<details>
<summary>Animated flow</summary>

![Sidecar flow](assets/sidecar.gif)

</details>

## Standalone

![Reverse proxy diagram](assets/reverseproxy.png)

Point `proxy.upstream` at the API, `https` included, and send clients to Vache.

## Configuration

[`configs/config.yaml`](configs/config.yaml) documents every option. Vache reads `config.yaml` from `CONFIGOR_DIR` (`/app/config` in the image, `./configs` by default).

Environment variables override the file. The name is the path in upper case:

| Variable | Option |
|---|---|
| `SERVER_PORT` | `server.port` |
| `PROXY_UPSTREAM_PROTOCOL`, `_HOST`, `_PORT` | `proxy.upstream.*` |
| `CACHE_REDIS_HOST`, `_PORT`, `_KIND` | `cache.redis.*` |
| `CACHE_TTL_SUCCESS`, `CACHE_TTL_ERROR` | `cache.ttl.*`, in seconds |
| `LOGGER_LEVEL` | `logger.level` |

## What gets cached

A request is cached when its method is in `cache.methods` and its path is not in `cache.exceptions`. The key is built from the method, host and the parts chosen in `cache.hash`.

Never cached:

- Requests with `Authorization` or `Cookie`, unless that header is in the key
- Responses with `Set-Cookie`, or `Cache-Control: no-store`, `no-cache` or `private`
- Responses that `Vary` on a header outside the key
- Status 206 and 304, and bodies over 10 MB

Always `miss`? Look at the response's `Vary` header, and add what it lists to `cache.hash.headers`.

Limits: upstream `max-age` is ignored (the TTL comes from the config), and there is no invalidation endpoint yet.

## Endpoints

| Path | |
|---|---|
| `/vache/healthz` | Health probe |
| `/vache/metrics` | Prometheus metrics |
| `/vache/openapi.yaml` | [OpenAPI spec](internal/server/openapi.yaml) for these endpoints |

## Development

```sh
make run          # needs an upstream on localhost:8000
make test         # unit tests, no Docker needed
make integration  # the real binary with a real Redis
make sidecar      # both images, with the port redirect
make lint
```

Pushing a `v1.2.3` tag publishes both images to GHCR, for amd64 and arm64.

Design decisions are in [`docs/adr`](docs/adr).

## License

[MIT](LICENSE)
