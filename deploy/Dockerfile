# syntax=docker/dockerfile:1
# Builds sleeve with its web page. Both build stages run on the machine that
# builds, so an image for another processor needs no emulation until the end.
FROM --platform=$BUILDPLATFORM oven/bun:1.4.5-alpine AS web
WORKDIR /src/web
COPY web/package.json web/bun.lock web/bunfig.toml ./
RUN bun install --frozen-lockfile
COPY web/ ./
RUN bun run build

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/*.go web/
COPY --from=web /src/web/out web/out
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X=main.version=$VERSION" -o /sleeve ./cmd/sleeve

FROM alpine:3.25
RUN apk add --no-cache ffmpeg chromaprint ca-certificates tzdata && ffmpeg -version >/dev/null && ffprobe -version >/dev/null && fpcalc -version >/dev/null
COPY --from=build /sleeve /usr/local/bin/sleeve
ENV SLEEVE_LISTEN=0.0.0.0:8337 SLEEVE_LIBRARY=/media/Music SLEEVE_WORK=/media/.sleeve SLEEVE_DATA=/data
EXPOSE 8337
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s CMD wget -qO- http://127.0.0.1:8337/healthz || exit 1
USER 1000:1000
ENTRYPOINT ["sleeve"]
CMD ["serve"]
