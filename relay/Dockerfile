FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bellcote-relay ./cmd/bellcote-relay
# The runtime image has no shell, so prepare the data folder here.
RUN mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /bellcote-relay /bellcote-relay
# Owned by the image's nonroot user (65532) so the relay can save state.
COPY --from=build --chown=65532:65532 /data /data
# Keep state on a volume so restarts resume where they left off.
ENV STATE_FILE=/data/bellcote-state.json
VOLUME /data
ENTRYPOINT ["/bellcote-relay"]
