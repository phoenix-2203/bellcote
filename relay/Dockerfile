FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bellcote-relay ./cmd/bellcote-relay

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /bellcote-relay /bellcote-relay
# Keep state on a volume so restarts resume where they left off.
ENV STATE_FILE=/data/bellcote-state.json
VOLUME /data
ENTRYPOINT ["/bellcote-relay"]
