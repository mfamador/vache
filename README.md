![Vache](assets/icon.png "Vache")

# Vrummmm REST Cache

Vrummmm REST Cache - Vache - is a reverse proxy that enables local in-memory cache with fallback to a centralized Redis.

## Vache as a kubernetes pod sidecar

### Diagram
![Vache](assets/sidecar.png "Vache")

### Flow
![Vache](assets/sidecar.gif "Vache")

## Vache as an isolated reverse proxy to an external API

### Diagram
![Vache](assets/reverseproxy.png "Vache")

## Documentation

In order to generate the documentation, swagger was used, more specifically this `go` module: https://github.com/swaggo/swag.

You can generate a swagger spec in either json or yaml format by installing that go module and running the following command:
```sh
$ swag init -g ./cmd/vache/main.go
```

This will create a `doc` folder in your current directory containing both the `swagger.json` and `swagger.yaml` files.

NOTE: the documentation is being automatically generated upon the docker image creation.

## Getting started

### Start a redis local container

```
docker run --name redis -d-p 6379:6379 redis redis-server
```

### Start the Vache reverse proxy to an example external API

```
docker run --name vache \
   -e CACHE_REDIS_HOST=host.docker.internal -e PROXY_UPSTREAM_PORT=443 \
   -e PROXY_UPSTREAM_PROTOCOL=https \
   -e PROXY_UPSTREAM_HOST=an-external-api.com \
   -e CACHE_TTL_SUCCESS=60 --rm -p 8080:8080 \
   marcoamador/vache:0.1.9 # update to latest tag
```

### Test it

```
curl -v 'http://localhost:8080/the-path-on-external-api'
```
