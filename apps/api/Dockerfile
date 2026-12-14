# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG RENDER_GIT_COMMIT=""
ARG GIT_SHA=dev
RUN VERSION="${RENDER_GIT_COMMIT:-${GIT_SHA}}" && \
    CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/api /api

EXPOSE 8080
ENTRYPOINT ["/api"]
