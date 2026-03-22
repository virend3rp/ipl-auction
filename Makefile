.PHONY: up down build test tidy

up:
	docker compose up --build -d

down:
	docker compose down -v

build:
	go build ./...

test:
	go test ./... -v -race

tidy:
	go mod tidy
