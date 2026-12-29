# syntax=docker/dockerfile:1

FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY scripts/fetch-libs.sh scripts/
RUN scripts/fetch-libs.sh /libs
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=none
ENV CGO_LDFLAGS=-L/libs GOFLAGS=-tags=onnx
RUN go build -trimpath \
    -ldflags "-s -w -r /lib -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/moderation ./cmd/moderation
# sherpa-onnx, which recognizes speech, comes with its own ONNX Runtime.
RUN cp "$(go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-linux)"/lib/x86_64-unknown-linux-gnu/libonnxruntime.so \
    "$(go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-linux)"/lib/x86_64-unknown-linux-gnu/libsherpa-onnx-c-api.so \
    /out/

# "make moderation-model-test" runs this stage with the real models.
FROM build AS test
ENV MODERATION_ONNX_RUNTIME=/libs/libonnxruntime.so.1.31.0
CMD ["go", "test", "-count=1", "-v", "./internal/onnx", "./internal/toxicity", "./internal/nsfw", "./internal/speech", "./cmd/moderation"]

# ONNX Runtime and the tokenizer need glibc and libstdc++, so the static image
# is not enough. The models are not inside, they are mounted read-only.
FROM gcr.io/distroless/cc-debian12:nonroot
COPY --from=build /libs/libonnxruntime.so.1.31.0 /out/*.so /lib/
COPY --from=build /out/moderation /moderation
ENV ORT_DISABLE_TELEMETRY=1
EXPOSE 8090
USER 65532:65532
ENTRYPOINT ["/moderation"]
