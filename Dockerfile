# --- Stage 1: build. Has the Go compiler; thrown away after the build. ---
FROM golang:1.26-alpine AS build
WORKDIR /src

# Copy only the module files first and download dependencies. Docker caches
# this layer, so changing code does not re-download every package.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# CGO_ENABLED=0 makes static binaries that need no C libraries in the run image.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/seed ./cmd/seed \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/triage ./cmd/triage

# --- Stage 2: run. Only the binaries, on a small Alpine image. ---
FROM alpine:3.22
# ca-certificates: needed for HTTPS calls to a hosted LLM API.
RUN apk add --no-cache ca-certificates \
 && adduser -D -H -u 10001 app
WORKDIR /app
COPY --from=build /out/ /app/
# Never run as root inside the container.
USER app
EXPOSE 8080
CMD ["/app/api"]
