FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/anchor-server ./cmd/anchor-server && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/anchor-worker ./cmd/anchor-worker && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/anchor-fakellm ./cmd/anchor-fakellm && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/anchor-effects ./cmd/anchor-effects

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=builder /out/anchor-server /usr/local/bin/anchor-server
COPY --from=builder /out/anchor-worker /usr/local/bin/anchor-worker
COPY --from=builder /out/anchor-fakellm /usr/local/bin/anchor-fakellm
COPY --from=builder /out/anchor-effects /usr/local/bin/anchor-effects
COPY --from=builder /src/configs /app/configs

USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/anchor-server"]
