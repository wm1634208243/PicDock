FROM golang:1.26-alpine AS build
ENV CGO_ENABLED=0 GOBIN=/out
RUN go install -trimpath -ldflags="-s -w" github.com/minio/minio@RELEASE.2025-10-15T17-29-55Z
RUN go install -trimpath -ldflags="-s -w" github.com/minio/mc@RELEASE.2025-08-13T08-35-41Z
RUN wget -O /out/MINIO-LICENSE https://raw.githubusercontent.com/minio/minio/RELEASE.2025-10-15T17-29-55Z/LICENSE \
    && wget -O /out/MC-LICENSE https://raw.githubusercontent.com/minio/mc/RELEASE.2025-08-13T08-35-41Z/LICENSE

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /out/minio /out/mc /usr/local/bin/
COPY --from=build /out/MINIO-LICENSE /out/MC-LICENSE /usr/share/licenses/minio/
LABEL org.opencontainers.image.source="https://github.com/minio/minio" \
      org.opencontainers.image.licenses="AGPL-3.0-only"
EXPOSE 9000 9001
HEALTHCHECK --interval=5s --timeout=5s --start-period=10s --retries=20 \
    CMD wget -q --spider http://127.0.0.1:9000/minio/health/live || exit 1
ENTRYPOINT ["minio"]
CMD ["server", "/data", "--console-address", ":9001"]
