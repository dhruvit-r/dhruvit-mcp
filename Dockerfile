FROM golang:1.25-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /bin/dhruvit-mcp .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /bin/dhruvit-mcp /usr/local/bin/dhruvit-mcp

USER 65534
EXPOSE 8080
ENTRYPOINT ["dhruvit-mcp"]
