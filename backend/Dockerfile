# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=none
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/ ./cmd/api ./cmd/worker

# Background jobs need FFmpeg, so the worker has its own image.
FROM alpine:3.23 AS worker
# hadolint ignore=DL3018
RUN apk add --no-cache ffmpeg
COPY --from=build /out/worker /worker
USER 65532:65532
ENTRYPOINT ["/worker"]

FROM gcr.io/distroless/static-debian12:nonroot AS api
COPY --from=build /out/api /api
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/api"]
