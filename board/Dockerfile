FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src/board
COPY board/go.mod board/go.sum ./
RUN --mount=type=secret,id=proxy_ca \
    if [ -f /run/secrets/proxy_ca ]; then export SSL_CERT_FILE=/run/secrets/proxy_ca; fi && \
    go mod download && go mod verify
COPY board/*.go board/fair.csv ./
COPY board/migrations/ migrations/
COPY board/web/ web/
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /board .

FROM scratch
WORKDIR /app
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /board /app/board
USER 65532:65532
ENV BOARD_ADDR=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["/app/board"]
