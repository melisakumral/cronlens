# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/cronlens ./cmd/cronlens

FROM alpine:3.21
RUN adduser -D -H -u 10001 cronlens
COPY --from=build /out/cronlens /usr/local/bin/cronlens
COPY testdata/crontab /etc/cronlens/crontab
USER cronlens
EXPOSE 7878
# Inside the container the dashboard must listen on all interfaces; publish
# the port on the host loopback only (see deploy/docker-compose.yml).
ENTRYPOINT ["cronlens"]
CMD ["serve", "-f", "/etc/cronlens/crontab", "-addr", "0.0.0.0:7878", "-allow-remote"]
