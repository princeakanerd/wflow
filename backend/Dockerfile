# syntax=docker/dockerfile:1.7
# Pehli Saans API: a static binary (pure-Go SQLite, no cgo) on distroless.
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/pehli-saans ./cmd/pehli-saans \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/pehli-saans /pehli-saans
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV PEHLI_HOST=0.0.0.0 \
    PEHLI_PORT=8787 \
    PEHLI_DB=/data/ward.sqlite
EXPOSE 8787
USER nonroot:nonroot
VOLUME ["/data"]
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 CMD ["/pehli-saans", "--healthcheck"]
ENTRYPOINT ["/pehli-saans"]
