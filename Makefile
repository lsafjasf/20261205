.PHONY: test race vet demo run

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

demo:
	go run . -demo

run:
	go run .
