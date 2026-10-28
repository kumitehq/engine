FROM denoland/deno:latest AS deno
ENV DENO_DIR=/deno-cache
WORKDIR /app
COPY ./ui/assets/deno.* ./ui/assets/package.json* ./
RUN --mount=type=cache,target=/deno-cache deno ci
COPY ./ui/assets/ .
RUN deno task build

FROM docker.io/golang:1-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=deno /app/dist ./ui/assets/dist
RUN CGO_ENABLED=0 go build -o builds/kumite -ldflags="-s -w" -trimpath ./cmd/kumite

FROM docker.io/alpine:3
ENV KE_BIND_ADDR=0.0.0.0:8000
ENV KE_SCENARIOS_PATH=/scenarios
WORKDIR /app
COPY --from=builder /app/builds/kumite .
RUN apk add --no-cache docker-cli
HEALTHCHECK CMD wget -q --spider "http://${KE_BIND_ADDR}/_/healthz"
CMD ["/app/kumite"]
