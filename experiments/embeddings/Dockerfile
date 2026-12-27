# syntax=docker/dockerfile:1

FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY scripts/fetch-libs.sh scripts/
RUN scripts/fetch-libs.sh /libs
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_LDFLAGS=-L/libs
RUN go vet ./... && go test ./... && go build -trimpath -ldflags "-s -w" -o /out/embeddings .

# The native libraries need glibc and libstdc++, so the static image is not enough.
FROM gcr.io/distroless/cc-debian12:nonroot
COPY --from=build /libs/libonnxruntime.so.1.31.0 /lib/
COPY --from=build /out/embeddings /embeddings
ENV ORT_DISABLE_TELEMETRY=1
USER 65532:65532
ENTRYPOINT ["/embeddings"]
