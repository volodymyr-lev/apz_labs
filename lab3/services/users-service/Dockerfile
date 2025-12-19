FROM golang:1.21-alpine AS builder

WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o service main.go

FROM alpine:latest
WORKDIR /root/
COPY --from=builder /app/service .
EXPOSE 8001
CMD ["./service"]
