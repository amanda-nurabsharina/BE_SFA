# Multi-stage Dockerfile for Santani SFA Go API (Grit Architecture)
FROM golang:1.25-alpine AS builder
WORKDIR /app

RUN apk add --no-cache git ca-certificates tzdata

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/santani-api ./cmd/api

FROM alpine:3.20
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Jakarta

COPY --from=builder /app/santani-api /app/santani-api
RUN mkdir -p /app/storage/apks /app/storage/uploads

EXPOSE 8080
CMD ["/app/santani-api"]
