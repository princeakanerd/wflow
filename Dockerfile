# syntax=docker/dockerfile:1.7
# Pehli Saans, the whole product: the web app (site + ward app) served by the
# Go API from one origin. backend/Dockerfile still builds the API alone.

FROM node:22-alpine AS web
WORKDIR /web
ENV PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.25-alpine AS api
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/pehli-saans ./cmd/pehli-saans \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /out/pehli-saans /pehli-saans
COPY --from=api --chown=nonroot:nonroot /out/data /data
COPY --from=web /web/dist /web
ENV PEHLI_HOST=0.0.0.0 \
    PEHLI_PORT=8787 \
    PEHLI_DB=/data/ward.sqlite \
    PEHLI_WEB_DIR=/web
EXPOSE 8787
USER nonroot:nonroot
VOLUME ["/data"]
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 CMD ["/pehli-saans", "--healthcheck"]
ENTRYPOINT ["/pehli-saans"]
