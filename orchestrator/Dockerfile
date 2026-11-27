FROM golang:1.26.5 AS build

WORKDIR /app

COPY go.mod /app
COPY go.sum /app
RUN go mod download

COPY . /app
RUN go build -o orchestrator cmd/server/main.go

CMD ["/app/orchestrator"]
