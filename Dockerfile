# Build stage
FROM golang:1.23-alpine AS builder

RUN apk add --no-cache gcc musl-dev

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=1 GOOS=linux go build -ldflags="-s -w" -o /app/history ./cmd/history

# Final stage
FROM alpine:3.20

RUN apk add --no-cache sqlite

COPY --from=builder /app/history /app/history

VOLUME /data

# Keep container running (for docker exec)
CMD ["tail", "-f", "/dev/null"]
