FROM golang:1.24.2

WORKDIR /app

COPY client.go .

RUN go build -o client client.go

# Аргументы будут переданы из docker-compose.yml
ENTRYPOINT ["./client"]