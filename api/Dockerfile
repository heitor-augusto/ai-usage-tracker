FROM golang:1.27-alpine AS build
WORKDIR /src
# Copia só os módulos primeiro: enquanto não mudarem, o download fica em cache.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /api ./cmd/api

FROM alpine:3.22
COPY --from=build /api /usr/local/bin/api
USER nobody
EXPOSE 8080
ENTRYPOINT ["api"]
