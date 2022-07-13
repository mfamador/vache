FROM golang:1.18 as builder

# Enable modules support
ENV GO111MODULE=on

RUN mkdir -p /build
WORKDIR /build

COPY go.mod go.sum ./

COPY . .

RUN go mod tidy

ENV CGO_ENABLED=0
# Compile static binary
RUN go build -ldflags "-s -w" ./cmd/vache

##################################################
# Final image
FROM alpine

RUN mkdir -p /app/config
WORKDIR /app

# Copy config
COPY --from=builder /build/config/config.yaml config/config.yaml
# Copy the binary from the previous stage
COPY --from=builder /build/vache vache

# Expose the proxy port.
EXPOSE 8080

CMD ["/app/vache"]
