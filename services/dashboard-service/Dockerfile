FROM golang:alpine AS builder

WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=auto

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/dashboard-service ./cmd/server

FROM alpine:3.21

RUN apk add --no-cache ca-certificates wget \
    && addgroup -S clubhub \
    && adduser -S -G clubhub clubhub

WORKDIR /app
COPY --from=builder /out/dashboard-service /app/dashboard-service

USER clubhub
EXPOSE 8086

CMD ["/app/dashboard-service"]
