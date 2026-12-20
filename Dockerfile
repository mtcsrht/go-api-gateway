FROM golang:1.27.5-alpine AS builder

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o go-api-gateway ./cmd/gateway/

FROM alpine:3.22

RUN apk add --no-cache curl

COPY --from=builder /build/go-api-gateway /go-api-gateway

EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=10 \
    CMD curl -fsS http://localhost:8080/healthz || curl -fsSk https://localhost:8080/healthz || exit 1

ENTRYPOINT ["/go-api-gateway"]