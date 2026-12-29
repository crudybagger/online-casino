# Build from the repository root: podman build -f board/Dockerfile -t localhost/casino-board:local .
FROM docker.io/library/golang:1.22-alpine AS build
WORKDIR /src/board
COPY board/go.mod ./
COPY board/*.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /board .

FROM scratch
WORKDIR /app
COPY --from=build /board /app/board
COPY board/web/ /app/web/
USER 65532:65532
ENV BOARD_ADDR=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["/app/board"]