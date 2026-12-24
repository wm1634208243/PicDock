FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY docs/ ./docs/
COPY picgo-plugin-picdock/ ./picgo-plugin-picdock/
COPY --from=web /src/internal/web/assets ./internal/web/assets
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/picdock ./cmd/picdock

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 10001 picdock \
    && adduser -D -u 10001 -G picdock picdock \
    && mkdir -p /data/uploads \
    && chown -R 10001:10001 /data
COPY --from=server /out/picdock /usr/local/bin/picdock
USER 10001:10001
WORKDIR /app
ENV LISTEN_ADDR=:8080 UPLOAD_DIR=/data/uploads
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s CMD ["picdock", "healthcheck"]
ENTRYPOINT ["picdock"]
