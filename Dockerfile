FROM golang:1.27.5-alpine3.24 AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /forms .

FROM alpine:3.24
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 service
COPY --from=build /forms /forms
USER 10001
# The container has 256 MB: Go gives memory back before this.
ENV PORT=8080 GOMEMLIMIT=140MiB
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=20s CMD wget -qO /dev/null http://127.0.0.1:8080/healthz
ENTRYPOINT ["/forms"]
