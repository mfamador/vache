FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w" -o /vache ./cmd/vache

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /vache /app/vache
COPY configs/config.yaml /app/config/config.yaml
ENV CONFIGOR_DIR=/app/config

EXPOSE 8080
ENTRYPOINT ["/app/vache"]
