# syntax=docker/dockerfile:1

# --- build stage -------------------------------------------------------------
FROM golang:1.24-alpine AS build

WORKDIR /src

# Dependencies are copied first so the module layer is cached independently of
# the source.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CGO is disabled so the binary is statically linked and runs on a scratch base.
# -trimpath keeps build paths out of the binary; -s -w drop the symbol table.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# --- runtime stage -----------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /

COPY --from=build /out/api /api

# distroless "nonroot" runs as uid/gid 65532 and ships no shell or toolchain.
USER nonroot:nonroot

EXPOSE 8080

ENV APP_ENV=production \
    HTTP_HOST=0.0.0.0 \
    HTTP_PORT=8080 \
    LOG_LEVEL=info \
    LOG_FORMAT=json

ENTRYPOINT ["/api"]
