.PHONY: run build migrate seed docker-up docker-down clean

run:
	go run ./cmd/server

build:
	go build -o bin/pulse-server.exe ./cmd/server

migrate:
	go run ./cmd/server --migrate-only

seed:
	go run ./cmd/server --seed-only

docker-up:
	docker-compose up -d

docker-down:
	docker-compose down

clean:
	rm -rf bin/
