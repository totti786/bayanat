# One static file in an empty image: no shell, no packages, no runtime.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X github.com/totti786/bayanat/internal/web.Version=$VERSION" \
      -o /out/bayanat ./cmd/bayanat

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/bayanat /bayanat
# The app starts as root only to take over the files in /data, then runs as
# this user.
ENV DATABASE_URL=file:/data/bayanat.db PORT=3000 RUN_AS=65532:65532
VOLUME /data
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=6s --start-period=10s CMD ["/bayanat", "healthcheck"]
ENTRYPOINT ["/bayanat"]
