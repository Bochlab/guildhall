# Built where it runs and compiled for the other platform, so no emulation is needed. The bases are pinned to what was
# tested: to update one, ask `docker buildx imagetools inspect <image>:<tag>` for its digest.
FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS ui
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=ui /src/web/dist web/dist
RUN scripts/notices.sh
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/guildhall ./cmd/guildhall && mkdir /data

# What scripts/package.sh makes a release's archives from: the same program as in the image.
FROM scratch AS files
COPY --from=build /out/guildhall /src/web/dist/licenses.txt.gz /

# Distroless has what the program needs besides itself: CA certificates and the time zones.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
LABEL org.opencontainers.image.source="https://github.com/Bochlab/guildhall"
COPY LICENSE NOTICE /usr/share/doc/guildhall/
COPY --from=build /src/web/dist/licenses.txt.gz /usr/share/doc/guildhall/THIRD_PARTY_NOTICES.txt.gz
COPY --from=build /out/guildhall /guildhall
COPY --from=build --chown=65532:65532 --chmod=0700 /data /data
USER 65532:65532
# The root file system may be read-only, so SQLite sorts what does not fit in memory in the data volume.
ENV TMPDIR=/data
VOLUME /data
EXPOSE 8080 8444
HEALTHCHECK --interval=30s --timeout=5s --start-period=150s --start-interval=2s CMD ["/guildhall", "healthcheck"]
ENTRYPOINT ["/guildhall"]
