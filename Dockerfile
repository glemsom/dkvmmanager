ARG BUILDPLATFORM=linux/amd64
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

# Pin tool versions for reproducible builds
ARG GOLANGCI_LINT_VERSION=v2.16.0

RUN apk add --no-cache git make gawk && \
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${GOLANGCI_LINT_VERSION}

WORKDIR /build

# Copy source first, then generate go.mod/go.sum inside container
COPY . .

# Initialize go.mod if not present, then tidy to generate go.sum
RUN if [ ! -f go.mod ]; then \
    go mod init github.com/glemsom/dkvmmanager; \
    fi && \
    go mod tidy

ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown

RUN CGO_ENABLED=0 go build \
    -ldflags "-X github.com/glemsom/dkvmmanager/internal/version.Version=${VERSION} \
              -X github.com/glemsom/dkvmmanager/internal/version.Commit=${COMMIT} \
              -X github.com/glemsom/dkvmmanager/internal/version.Date=${DATE} \
              -extldflags '-static'" \
    -o dkvmmanager .

ARG TARGETPLATFORM=linux/amd64
FROM --platform=$BUILDPLATFORM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS runtime

RUN apk add --no-cache ca-certificates gawk go yq jq

WORKDIR /app

COPY --from=builder /build/dkvmmanager /usr/local/bin/
COPY --from=builder /go/bin/golangci-lint /usr/local/bin/

ENTRYPOINT ["dkvmmanager"]
