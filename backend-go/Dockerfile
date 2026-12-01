# syntax=docker/dockerfile:1.7
# Contexto: backend-go/ (go.mod vive aqui). Não copiar caminhos da raiz do repositório.
# Multi-stage: golang:1.22-alpine → alpine:3.20
# HEALTHCHECK: https://docs.docker.com/reference/dockerfile/#healthcheck
FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/seed ./cmd/seed

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget \
 && addgroup -S app && adduser -S app -G app
COPY --from=build /out/server /usr/local/bin/server
COPY --from=build /out/migrate /usr/local/bin/migrate
COPY --from=build /out/seed /usr/local/bin/seed
USER app
EXPOSE 8080
HEALTHCHECK --interval=5s --timeout=3s --start-period=5s --retries=12 \
  CMD ["wget", "-q", "--spider", "http://127.0.0.1:8080/ready"]
CMD ["server"]
