# syntax=docker/dockerfile:1

FROM golang:1.26.3 AS build
WORKDIR /src

# Cache module downloads separately from the source.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# modernc.org/sqlite is pure Go, so CGO can stay disabled and the binary can run
# on a distroless static image.
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/tubectl .

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/tubectl /tubectl
COPY registered_videos.yaml /registered_videos.yaml

# The scheduled job invokes the worker command. Other tubectl subcommands remain
# available for debugging with:
#   docker run --rm --entrypoint /tubectl <image> video get --video-id ...
USER nonroot:nonroot
ENTRYPOINT ["/tubectl", "worker"]
