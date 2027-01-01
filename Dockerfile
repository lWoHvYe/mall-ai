#
# Image definition owned by mall-ai (P0 step 4 migration).
# The binary to build is chosen with SERVICE; default ai.
#
#   docker build --build-arg SERVICE=ai -t mall/ai:dev .
#
FROM golang:1.27.5-alpine AS builder
ARG SERVICE=ai
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}
RUN test -n "$SERVICE" || ( echo "SERVICE build arg is required" >&2; exit 1 )
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app "./cmd/${SERVICE}"

FROM alpine:3.20 AS runtime
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S -g 10001 app \
    && adduser -S -D -H -u 10001 -G app app
WORKDIR /app
COPY --from=builder /out/app /app/app
USER 10001:10001
EXPOSE 9111
ENTRYPOINT ["/app/app"]
