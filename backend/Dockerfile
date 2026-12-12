FROM golang:1.24-alpine AS builder
WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /ibs-server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /ibs-radtest ./cmd/radtest

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata postgresql16-client
WORKDIR /app
COPY --from=builder /ibs-server /usr/local/bin/ibs-server
COPY --from=builder /ibs-radtest /usr/local/bin/ibs-radtest
COPY migrations ./migrations

EXPOSE 8080 1812/udp 1813/udp
ENTRYPOINT ["ibs-server"]
