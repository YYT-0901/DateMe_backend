FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
COPY web ./web
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/dateme ./cmd/dateme

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget \
    && adduser -D -H -u 10001 dateme
COPY --from=builder /out/dateme /usr/local/bin/dateme
USER dateme
EXPOSE 8888
ENTRYPOINT ["/usr/local/bin/dateme"]