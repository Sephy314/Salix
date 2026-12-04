# syntax=docker/dockerfile:1
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/salix-docker ./cmd/salix-docker

FROM alpine:3.21 AS runtime
RUN apk add --no-cache ca-certificates && addgroup -S salix && adduser -S -G salix salix
RUN mkdir -p /etc/salix /run/salix-secrets/node-0 /run/salix-secrets/node-1 /run/salix-secrets/node-2 /run/salix-secrets/node-3 /run/salix-secrets/client \
	&& chown -R salix:salix /etc/salix /run/salix-secrets
COPY --from=build /out/salix-docker /usr/local/bin/salix-docker
USER salix
EXPOSE 9000 8080
ENTRYPOINT ["/usr/local/bin/salix-docker"]
CMD ["node"]
