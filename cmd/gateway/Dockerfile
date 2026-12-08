FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -mod=mod -trimpath -o /out/service ./cmd/gateway
FROM alpine:3.21
RUN addgroup -S app && adduser -S -G app app && mkdir -p /data/artifacts && chown -R app:app /data
COPY --from=builder /out/service /usr/local/bin/service
USER app
ENTRYPOINT ["/usr/local/bin/service"]
