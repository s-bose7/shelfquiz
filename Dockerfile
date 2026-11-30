# 1) build the React app
# certs/*.crt: optional extra CAs for networks that inspect TLS (e.g. a corporate
# Cloudflare WARP gateway). Empty on a normal network or server.
FROM node:24-alpine AS web
COPY certs/ /certs/
RUN cat /certs/*.crt > /certs/extra.pem 2>/dev/null || true
ENV NODE_EXTRA_CA_CERTS=/certs/extra.pem
WORKDIR /web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2) build the Go server
FROM golang:1.26-bookworm AS api
COPY certs/ /usr/local/share/ca-certificates/extra/
RUN update-ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /shelfquiz .

# 3) runtime: poppler-utils gives pdftotext/pdfinfo
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends poppler-utils ca-certificates \
 && rm -rf /var/lib/apt/lists/* && useradd -r -u 10001 app && mkdir -p /data/uploads && chown -R app /data
COPY certs/ /usr/local/share/ca-certificates/extra/
RUN update-ca-certificates
COPY --from=api /shelfquiz /app/shelfquiz
COPY --from=web /web/dist /app/web
ENV STATIC_DIR=/app/web UPLOAD_DIR=/data/uploads PORT=8080
USER app
EXPOSE 8080
CMD ["/app/shelfquiz"]
