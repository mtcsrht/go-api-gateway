# go-api-gateway

A small HTTP reverse proxy that discovers its backends from Docker container labels. Add three labels to a container and the gateway routes a path prefix to it. No config file needs editing and nothing needs restarting.

```
client ──► gateway :8080 ──/whoami/*──► whoami  container :80
                         └─/whoami2/*─► whoami2 container :80
```

## How it works

- At startup the gateway lists containers labelled `reverse-proxy=true` through the Docker API.
- It reads `reverse-proxy.route` (path prefix) and `reverse-proxy.port` (container port) from each one, and proxies to the container's IP on that port.
- It watches Docker `start` and `die` events and rebuilds the route table each time, so routes follow containers coming and going.
- The route prefix is stripped before forwarding: `GET /whoami/api/x` reaches the backend as `GET /api/x`.
- Request headers, `Authorization` included, are forwarded unchanged. Hop-by-hop headers are dropped and `X-Forwarded-For`/`-Host`/`-Proto` are set.

## Quick start

You need Docker with Compose v2.

```sh
docker network create reverse-proxy-network
docker compose up -d --build
curl http://localhost:8080/whoami
curl http://localhost:8080/whoami2
```

`compose.yml` starts the gateway and two example [`traefik/whoami`](https://github.com/traefik/whoami) backends.

## Exposing a service

Put the container on the same Docker network as the gateway and add these labels:

```yaml
services:
  my-api:
    image: my-api
    networks:
      - reverse-proxy
    labels:
      - reverse-proxy=true
      - reverse-proxy.route=/my-api
      - reverse-proxy.port=8080   # port the app listens on inside the container

networks:
  reverse-proxy:
    name: reverse-proxy-network
    external: true
```

The gateway skips (and logs a warning for) any container that:
- is missing `route` or has a non-numeric `port`
- has no network IP
- uses a route another container already took (the first one wins)

## Endpoints

| Path       | Purpose                                                       |
|------------|---------------------------------------------------------------|
| `/healthz` | Liveness: `200` while the process is serving.                 |
| `/readyz`  | Readiness: `200` if the Docker daemon answers a ping within 2 s, else `503`. |
| `/<route>` | Proxied to the matching container.                            |

## Configuration

Configuration comes from environment variables. A `.env` file in the working directory is loaded if one exists, and real environment variables take precedence over it. Copy `.env.example` to get started. Every setting is optional.

| Variable                      | Default               | Description                         |
|-------------------------------|-----------------------|-------------------------------------|
| `GATEWAY_ADDR`                | `:8080`               | Listen address                      |
| `GATEWAY_READ_HEADER_TIMEOUT` | `5s`                  | Go duration                         |
| `GATEWAY_READ_TIMEOUT`        | `30s`                 |                                     |
| `GATEWAY_WRITE_TIMEOUT`       | `35s`                 |                                     |
| `GATEWAY_IDLE_TIMEOUT`        | `80s`                 |                                     |
| `GATEWAY_MAX_HEADER_BYTES`    | `1048576`             |                                     |
| `GATEWAY_TLS_CERT`            | (empty)               | Path to PEM certificate; enables HTTPS |
| `GATEWAY_TLS_KEY`             | (empty)               | Path to PEM private key             |
| `GATEWAY_LABEL_ENABLE`        | `reverse-proxy`       | Label that opts a container in      |
| `GATEWAY_LABEL_ROUTE`         | `reverse-proxy.route` | Label holding the path prefix       |
| `GATEWAY_LABEL_PORT`          | `reverse-proxy.port`  | Label holding the container port    |

The gateway won't start if any duration or number fails to parse, or if only one of `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` is set.

The Docker client uses the standard `DOCKER_HOST` and `DOCKER_*` variables, and falls back to `/var/run/docker.sock`.

## TLS termination

Set `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` and the gateway serves HTTPS (HTTP/2 included) on `GATEWAY_ADDR` instead of plain HTTP. TLS ends at the gateway, and backends still receive plain HTTP with `X-Forwarded-Proto: https`.

With Compose, `./certs` is mounted read-only at `/certs`. For local testing, [mkcert](https://github.com/FiloSottile/mkcert) makes a certificate your browser trusts:

```sh
mkdir certs
mkcert -cert-file certs/cert.pem -key-file certs/key.pem localhost
echo 'GATEWAY_TLS_CERT=/certs/cert.pem' >> .env
echo 'GATEWAY_TLS_KEY=/certs/key.pem'   >> .env
docker compose up -d --build
curl https://localhost:8080/whoami
```

Certificates are read once at startup, so restart the gateway after renewing them.

## Running outside Docker

```sh
go run ./cmd/gateway
```

This needs Go 1.26+ and access to the Docker socket. The gateway proxies straight to container IPs, so the host must be able to reach them. That works on Linux but not with Docker Desktop on macOS or Windows, where you should run the gateway through Compose instead.

## Limitations

- One listener: either HTTP or HTTPS, not both, and no HTTP-to-HTTPS redirect. No automatic certificates (ACME/Let's Encrypt).
- Traffic from the gateway to backends is plain HTTP, so keep the Docker network private.
- The gateway does no authentication or authorization. Every backend must check credentials itself.
- Routing is by path prefix only, not by host or method.
- Each route has one backend, with no load balancing across replicas.
- If a container is attached to several networks, the gateway uses the first IP it finds, which may not be on the gateway's network.

## Security note

The gateway mounts `/var/run/docker.sock`, read-only in `compose.yml`. Read-only only stops writes to the socket file. It does not restrict the Docker API, so anyone who controls the gateway process can control the Docker daemon. Don't expose it to untrusted networks without hardening, for example a socket proxy that allows only `GET /containers` and `/events`.
