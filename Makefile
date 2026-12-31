.PHONY: test run docker

test:
	go vet ./...
	go test -race ./...

run:
	go run ./cmd/hello

docker:
	docker build -t cpguard-hello .
	docker run --rm -p 8080:8080 cpguard-hello

COMPOSE = docker compose -f deploy/compose.yaml

.PHONY: demo-up demo-down status push-good push-a push-b push-c

demo-up:
	sh scripts/broadcast.sh deploy/configs/good.json
	$(COMPOSE) up -d --build

demo-down:
	$(COMPOSE) down

status:
	sh scripts/status.sh

push-good:
	sh scripts/broadcast.sh deploy/configs/good.json
push-a:
	sh scripts/broadcast.sh deploy/configs/bug-a.json
push-b:
	sh scripts/broadcast.sh deploy/configs/bug-b.json
push-c:
	sh scripts/broadcast.sh deploy/configs/bug-c.json

MODULE = github.com/Monish0306/cpguard

.PHONY: proto

proto:
	protoc -I . --go_out=. --go_opt=module=$(MODULE) --go-grpc_out=. --go-grpc_opt=module=$(MODULE) proto/epochguard.proto
