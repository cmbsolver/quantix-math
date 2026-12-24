# Stage 1: Build the application
FROM golang:1.27.5-bookworm AS builder

RUN apt-get update && apt-get install -y --no-install-recommends build-essential \
    && rm -rf /var/lib/apt/lists/*

# Set the working directory inside the container
WORKDIR /app

# Copy go.mod and go.sum files first for better layer caching
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the source code
COPY . .

# DuckDB's native driver requires CGO.
RUN CGO_ENABLED=1 GOOS=linux go build -o quantix-math .

# Stage 2: Run the application
FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates libstdc++6 tzdata \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Copy the binary from the builder stage
COPY --from=builder /app/quantix-math .

# Copy runtime assets required by the application
COPY --from=builder /app/views ./views
COPY --from=builder /app/assets ./assets
COPY --from=builder /app/settings ./settings

# Expose the port the app listens on (from app.Listen(":3301"))
EXPOSE 3301
ENV QUANTIX_DB_PATH=/data/quantix.duckdb

# Run the binary
CMD ["./quantix-math"]