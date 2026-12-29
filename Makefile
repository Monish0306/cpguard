.PHONY: test run docker

test:
	go vet ./...
	go test -race ./...

run:
	go run ./cmd/hello

docker:
	docker build -t cpguard-hello .
	docker run --rm -p 8080:8080 cpguard-hello
