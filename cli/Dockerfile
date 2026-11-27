FROM golang:1.26.5 AS build

WORKDIR /app

COPY go.mod /app
COPY go.sum /app
RUN go mod download

COPY . /app
RUN go build -o cli cmd/cli/main.go

CMD ["/app/cli"]
