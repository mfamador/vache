![Vache](assets/icon.png "Vache")

# Vrummmm REST Cache

Vrummmm REST Cache - Vache - is a reverse proxy that enables local in-memory cache with fallback to a centralized Redis.

## Vache as a kubernetes pod sidecar

### Diagram
![Vache](assets/sidecar.png "Vache")

### Flow
![Vache](assets/sidecar.gif "Vache")

## Documentation

In order to generate the documentation, swagger was used, more specifically this `go` module: https://github.com/swaggo/swag.

You can generate a swagger spec in either json or yaml format by installing that go module and running the following command:
```sh
$ swag init -g ./cmd/vache/main.go
```

This will create a `doc` folder in your current directory containing both the `swagger.json` and `swagger.yaml` files.

NOTE: the documentation is being automatically generated upon the docker image creation.

