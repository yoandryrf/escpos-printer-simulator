FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/printersim ./cmd/printersim

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/printersim /printersim
EXPOSE 9100 8080
VOLUME /jobs
ENTRYPOINT ["/printersim", "--http", ":8080", "--jobs-dir", "/jobs"]
