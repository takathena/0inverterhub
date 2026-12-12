# syntax=docker/dockerfile:1

FROM golang:1.23-alpine AS build
WORKDIR /src
RUN apk add --no-cache ca-certificates tzdata
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/inverterhub ./cmd/inverterhub

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata wget && adduser -D -H -u 10001 inverterhub
WORKDIR /app
COPY --from=build /out/inverterhub /app/inverterhub
USER inverterhub
EXPOSE 8080
ENTRYPOINT ["/app/inverterhub"]
