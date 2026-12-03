FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum vendor ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -ldflags="-s -w" -o /out/service .

FROM alpine:3.20

RUN apk add --no-cache ca-certificates
COPY --from=build /out/service /service
USER nobody
EXPOSE 8080
ENTRYPOINT ["/service"]
