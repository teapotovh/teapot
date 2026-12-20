# This file is intended to be used apart from the containing source code tree.

FROM golang:1.26-alpine AS builder

ARG SORA_VERSION="v1.1.1"

RUN apk add --no-cache git ca-certificates

RUN git clone --depth 1 --branch ${SORA_VERSION} https://github.com/teapotovh/sora /sora

WORKDIR /sora

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /sora/sora ./cmd/sora
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /sora/sora-admin ./cmd/sora-admin

FROM gcr.io/distroless/static-debian13

COPY --from=builder /sora/sora /bin/sora
COPY --from=builder /sora/sora-admin /bin/sora-admin

EXPOSE 143 24 4190
VOLUME ["/var/cache/sora", "/var/spool/sora"]

ENTRYPOINT ["/bin/sora"]
CMD ["-config", "/etc/sora/config.toml"]
