FROM golang:1.27-alpine3.24 AS builder
RUN apk add --no-cache build-base
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -trimpath -o /textql .

FROM alpine:3.24
LABEL org.opencontainers.image.source="https://github.com/dinedal/textql"
RUN apk add --no-cache sqlite && mkdir /data && chown 65532:65532 /data
COPY --from=builder /textql /usr/local/bin/textql
COPY LICENSE THIRD_PARTY_NOTICES /usr/share/licenses/textql/
WORKDIR /data
USER 65532:65532
ENTRYPOINT ["textql"]
