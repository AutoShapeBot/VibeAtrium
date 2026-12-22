# syntax=docker/dockerfile:1

FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG TARGETOS=linux
ARG TARGETARCH=arm64
RUN GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/vibeatrium ./cmd/server

FROM alpine:3.20
RUN adduser -D -u 10001 vibeatrium
WORKDIR /app
COPY --from=build /out/vibeatrium /app/vibeatrium
RUN mkdir -p /data/storage && chown -R vibeatrium:vibeatrium /data
USER vibeatrium
ENV VIBE_ADDR=":8080" \
    VIBE_STORAGE_DIR="/data/storage" \
    VIBE_PUBLIC_BASE_URL="http://localhost:8080"
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["/app/vibeatrium"]
