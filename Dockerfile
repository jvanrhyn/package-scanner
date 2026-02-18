# Build stage
FROM golang:1.24-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown

RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags "-s -w -X github.com/squarehole/package-scanner/cmd.version=${VERSION} \
    -X github.com/squarehole/package-scanner/cmd.commit=${COMMIT} \
    -X github.com/squarehole/package-scanner/cmd.buildDate=${BUILD_DATE}" \
    -o /app/package-scanner .

# Runtime stage
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S scanner && adduser -S scanner -G scanner

COPY --from=builder /app/package-scanner /usr/local/bin/package-scanner

USER scanner
WORKDIR /home/scanner

ENTRYPOINT ["package-scanner"]
