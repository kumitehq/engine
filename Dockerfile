FROM denoland/deno:latest AS deno
ENV DENO_DIR=/deno-cache
WORKDIR /app
COPY ./ui/assets/deno.* ./ui/assets/package.json* ./
RUN --mount=type=cache,target=/deno-cache deno ci
COPY ./ui/assets/ .
RUN deno task build

FROM docker.io/golang:1-alpine AS builder
ARG VERSION="latest"
ARG BUILD="dev"
WORKDIR /app
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=deno /app/dist ./ui/assets/dist
RUN go build -o builds/kumite -ldflags="-s -w -X main.version=${VERSION} -X main.build=${BUILD}" -trimpath ./cmd/kumite

FROM docker.io/alpine:3
ENV KE_BIND_ADDR=0.0.0.0:8000
ENV KE_DATA_PATH=/app/var
WORKDIR /app
COPY --from=builder /app/builds/kumite .
RUN apk update && apk add docker-cli
# RUN adduser -s /bin/sh -S app -u 1000
# USER app
# HEALTHCHECK CMD wget -q --spider "http://${APP_ADDR}/_/healthz"
CMD ["/app/kumite"]
