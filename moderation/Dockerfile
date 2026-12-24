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
    -o /out/moderation ./cmd/moderation

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/moderation /moderation
EXPOSE 8090
USER 65532:65532
ENTRYPOINT ["/moderation"]
