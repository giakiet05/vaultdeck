# syntax=docker/dockerfile:1

# 1. Build the React web UI.
FROM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2. Build the Go server with the web UI embedded.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ofs ./cmd/server
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ofs-admin ./cmd/admin

# 3. Minimal runtime image, non-root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ofs /ofs
COPY --from=build /out/ofs-admin /ofs-admin
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/ofs"]
