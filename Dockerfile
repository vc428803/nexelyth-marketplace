FROM node:22-bookworm-slim AS web
WORKDIR /src
COPY client/package.json client/package-lock.json ./
RUN npm ci
COPY client/index.html client/vite.config.js client/tsconfig.json ./
COPY client/src ./src
COPY client/public ./public
RUN VITE_API_BASE_URL=/marketplace-api npm run build

FROM golang:1.25-bookworm AS api
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/cmd/api ./cmd/api
COPY server/internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /out/nexelyth-api ./cmd/api

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=api /out/nexelyth-api /app/nexelyth-api
COPY --from=web /src/dist /app/web
ENV MARKETPLACE_WEB_DIR=/app/web GIN_MODE=release POSTGRES_PORT=10000
EXPOSE 10000
USER 65532:65532
ENTRYPOINT ["/app/nexelyth-api"]
