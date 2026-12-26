# syntax=docker/dockerfile:1

FROM golang:1.22-alpine AS build
WORKDIR /src
ENV GOPROXY=https://goproxy.cn,direct
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/dualsub .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates ffmpeg tzdata libarchive-tools fontconfig font-droid-nonlatin \
 && mkdir -p /usr/share/fonts/dualsub \
 && mv /usr/share/fonts/droid-nonlatin/DroidSansFallbackFull.ttf /usr/share/fonts/dualsub/ \
 && apk del font-droid-nonlatin \
 && fc-cache -f
COPY --from=build /out/dualsub /usr/local/bin/dualsub

ENV DUALSUB_ADDR=:8787 \
    DUALSUB_ROOT=/videos \
    TZ=Asia/Shanghai

EXPOSE 8787
VOLUME ["/videos"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8787/ >/dev/null || exit 1

ENTRYPOINT ["dualsub"]
CMD ["serve"]
