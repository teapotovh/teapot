# This file is intended to be used apart from the containing source code tree.

FROM golang:1.26-alpine AS builder

ARG SORA_VERSION="b2ebf6617a6c21261beb2efa59e1cbea5139e3c2"

RUN apk add --no-cache git ca-certificates

RUN git clone https://github.com/teapotovh/sora /sora && \
    cd /sora && \
    git checkout "${SORA_VERSION}"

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
