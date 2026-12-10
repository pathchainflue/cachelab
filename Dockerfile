# Optional packaging. The supported artifact is a static Go binary.
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY . .
ENV CGO_ENABLED=0
RUN go build -ldflags="-s -w -X main.Version=0.1.0" -o /cachelab .

FROM scratch
COPY --from=build /cachelab /cachelab
ENTRYPOINT ["/cachelab"]
