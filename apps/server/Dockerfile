# syntax=docker/dockerfile:1

# 1. Build the Go API server and admin CLI.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/vaultdeck ./cmd/server
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/vaultdeck-admin ./cmd/admin

# 2. Minimal runtime image, non-root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/vaultdeck /vaultdeck
COPY --from=build /out/vaultdeck-admin /vaultdeck-admin
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/vaultdeck"]
