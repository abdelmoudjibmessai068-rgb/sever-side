FROM golang:1.24-alpine AS builder
WORKDIR /app

RUN go install github.com/a-h/templ/cmd/templ@v0.3.1118

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN /go/bin/templ generate
RUN CGO_ENABLED=0 GOOS=linux go build -o /docsign ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && adduser -D -H appuser
WORKDIR /app

COPY --from=builder /docsign /app/docsign
RUN mkdir -p /data/uploads && chown -R appuser:appuser /data

USER appuser
ENV PORT=8080 STORAGE_DIR=/data/uploads
EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/health || exit 1

CMD ["/app/docsign"]
