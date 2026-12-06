FROM golang:alpine AS builder

WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=auto

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/attendance-service ./cmd/server

FROM alpine:3.21

RUN apk add --no-cache ca-certificates wget \
    && addgroup -S clubhub \
    && adduser -S -G clubhub clubhub

WORKDIR /app
COPY --from=builder /out/attendance-service /app/attendance-service
COPY --from=builder /src/migrations /app/migrations

USER clubhub
EXPOSE 8085

CMD ["/app/attendance-service"]
