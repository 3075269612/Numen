FROM golang:1.22-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/numen ./cmd/numen

FROM alpine:3.20

RUN addgroup -S numen && adduser -S -G numen numen

WORKDIR /app

COPY --from=build /out/numen /usr/local/bin/numen
COPY testdata /app/testdata

RUN mkdir -p /app/data /app/reports && chown -R numen:numen /app

USER numen

EXPOSE 8787

ENTRYPOINT ["numen"]
CMD ["serve", "--addr", "0.0.0.0:8787", "--store", "file", "--data-dir", "/app/data"]
