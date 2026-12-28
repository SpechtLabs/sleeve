# The released image. GoReleaser puts the binaries it built for the archives
# into the build context, one directory per platform. deploy/Dockerfile builds
# the same image from source.
FROM alpine:3.25
ARG TARGETPLATFORM
RUN apk add --no-cache ffmpeg chromaprint ca-certificates tzdata
COPY $TARGETPLATFORM/sleeve /usr/local/bin/sleeve
ENV SLEEVE_LISTEN=0.0.0.0:8337 SLEEVE_LIBRARY=/media/Music SLEEVE_WORK=/media/.sleeve SLEEVE_DATA=/data
EXPOSE 8337
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s CMD wget -qO- http://127.0.0.1:8337/healthz || exit 1
USER 1000:1000
ENTRYPOINT ["sleeve"]
CMD ["serve"]
