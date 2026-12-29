FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
RUN CGO_ENABLED=0 go build -o /hello ./cmd/hello

FROM alpine:3
RUN adduser -D app
USER app
COPY --from=build /hello /hello
EXPOSE 8080
ENTRYPOINT ["/hello"]
