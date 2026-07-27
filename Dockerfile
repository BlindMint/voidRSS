# syntax=docker/dockerfile:1.7

FROM node:24-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run check && npm run build

FROM golang:1.26-alpine AS backend
ARG VERSION=dev
ENV CGO_ENABLED=0
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend /src/frontend/build/ ./internal/server/static/
RUN go test ./... && \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/voidrss ./cmd/voidrss

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -g 1000 voidrss && \
    adduser -D -H -u 1000 -G voidrss voidrss
COPY --from=backend /out/voidrss /usr/local/bin/voidrss
RUN mkdir -p /data && chown voidrss:voidrss /data
USER voidrss:voidrss
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/usr/local/bin/voidrss", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/voidrss"]
CMD ["serve"]
