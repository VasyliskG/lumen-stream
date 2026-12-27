# syntax=docker/dockerfile:1

FROM golang:1.27-bookworm AS build
RUN apt-get update && apt-get install -y --no-install-recommends cmake=3.25.1-1 && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY scripts/build-whisper.sh scripts/
RUN scripts/build-whisper.sh /opt/whisper
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_CFLAGS=-I/opt/whisper/include CGO_LDFLAGS=-L/opt/whisper/lib
RUN go vet ./... && go test ./... && go build -trimpath -ldflags "-s -w -r /lib" -o /out/probe .
SHELL ["/bin/bash", "-c"]
RUN cp "$(go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-linux)"/lib/x86_64-unknown-linux-gnu/lib{onnxruntime,sherpa-onnx-c-api}.so /out/

# The native libraries need glibc and libstdc++, so the static image is not enough.
FROM gcr.io/distroless/cc-debian12:nonroot
COPY --from=build /out/*.so /lib/
COPY --from=build /out/probe /probe
ENV ORT_DISABLE_TELEMETRY=1
USER 65532:65532
ENTRYPOINT ["/probe"]
