# Stage 1: Build Go application
FROM golang:1.26.11-alpine AS build

WORKDIR /src

# Download dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Swagger artifacts are committed from the root openapi.yaml contract.
# Run `go run ./cmd/specgen -check` from backend before building.

# Build binary
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -o /out/server \
    ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/migrate ./cmd/migrate
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/catalog ./cmd/catalog
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/moderate ./cmd/moderate
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/maintain ./cmd/maintain

# Stage 2: Run application
FROM alpine:3.23

RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -u 10001 app

WORKDIR /app

COPY --from=build --chown=app:app /out/server ./server
COPY --from=build --chown=app:app /out/migrate ./migrate
COPY --from=build --chown=app:app /out/catalog ./catalog
COPY --from=build --chown=app:app /out/moderate ./moderate
COPY --from=build --chown=app:app /out/maintain ./maintain
COPY --from=build --chown=app:app /src/data/locations.json ./data/locations.json

USER app

EXPOSE 8080

CMD ["./server"]
