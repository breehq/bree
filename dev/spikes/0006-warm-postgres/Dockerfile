FROM golang:1.26-alpine AS build
WORKDIR /src
COPY main.go .
RUN go mod init spike && CGO_ENABLED=0 go build -o /warm-pg .

FROM alpine:3.22
RUN apk add --no-cache postgresql17 postgresql17-client su-exec
COPY --from=build /warm-pg /warm-pg
ENTRYPOINT ["/warm-pg"]
