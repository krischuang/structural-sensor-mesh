FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/ingest-service ./cmd/ingest-service

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ingest-service /ingest-service
USER nonroot:nonroot
ENTRYPOINT ["/ingest-service"]
