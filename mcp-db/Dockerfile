FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mcp-db ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/mcp-db /mcp-db
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/mcp-db"]
