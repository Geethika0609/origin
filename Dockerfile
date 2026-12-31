FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/origin ./cmd/origin

FROM alpine:3.21

WORKDIR /app

RUN mkdir -p /app/media

COPY --from=builder /out/origin /app/origin

ENV PORT=8000 \
    MEDIA_DIR=/app/media \
    LOG_LEVEL=info

EXPOSE 8000

ENTRYPOINT ["/app/origin"]
