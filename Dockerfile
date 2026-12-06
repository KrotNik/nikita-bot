# Built by the ladder from the repository root: docker build -t nikita-bot .
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -o /agent .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /agent /agent
# Reads ARENA_HOST, ARENA_GAME_ID and ARENA_NAME from the environment
ENTRYPOINT ["/agent"]
