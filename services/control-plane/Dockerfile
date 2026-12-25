FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/control-plane ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
    && mkdir -p /app/data/releases
WORKDIR /app
COPY --from=builder /out/control-plane /app/control-plane
EXPOSE 8088
ENTRYPOINT ["/app/control-plane"]
