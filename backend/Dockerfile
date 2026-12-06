# syntax=docker/dockerfile:1

# API image: the server and the admin-grant CLI. Schema migrations are not in this image; run
# `prisma migrate deploy` from backend/ (Node + Prisma) before rolling out a new version.

# The builder runs natively on the CI machine; Go cross-compiles to the target arch without QEMU.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/admin-grant ./cmd/admin-grant

FROM alpine:3.21
RUN apk --no-cache add ca-certificates tzdata \
 && addgroup -S -g 10001 app && adduser -S -u 10001 -G app app
WORKDIR /app
COPY --from=builder /out/server /out/admin-grant ./
# In production the server listens on 127.0.0.1 by default (only cloudflared on the same host). Inside a
# container that would be unreachable, so the image listens on every interface; the container network
# decides who can reach it (keep cloudflared the only path, CLAUDE.md §13). Configuration comes from the
# environment, never from a baked-in .env (SKIP_DOTENV).
ENV GIN_MODE=release \
    PORT=8080 \
    BIND_ADDR=0.0.0.0 \
    SKIP_DOTENV=1
USER app
EXPOSE 8080
CMD ["./server"]
