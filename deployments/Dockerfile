# syntax=docker/dockerfile:1
# Build from the repository root:  docker build -f deployments/Dockerfile -t stockbox-backend .
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/api /app/api
COPY configs/config.yaml /app/configs/config.yaml
# No credentials are baked in. Provide them as environment variables:
#   DATABASE_URL (or DB_HOST/DB_PORT/DB_NAME), DB_USERNAME, DB_PASSWORD, JWT_SIGNING_KEY
ENV CONFIG_PATH=/app/configs/config.yaml
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/api"]
CMD ["serve"]
