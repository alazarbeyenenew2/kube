# Single image: Go API + built React frontend, served from one origin.

FROM node:22-alpine AS web
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.26-alpine AS api
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN go test ./internal/simulator/ ./internal/challenge/ ./internal/progress/ ./internal/content/ \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/kubelab-api ./cmd/api

FROM alpine:3.21
RUN adduser -D -H -u 10001 kubelab
WORKDIR /app
COPY --from=api /out/kubelab-api /app/kubelab-api
COPY --from=web /web/dist /app/web
USER kubelab
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/api/v1/health >/dev/null || exit 1
EXPOSE 8080
ENV KUBELAB_STATIC_DIR=/app/web
ENTRYPOINT ["/app/kubelab-api"]
