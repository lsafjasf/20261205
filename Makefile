.PHONY: test vet build demo clean

test:
	go test ./...

vet:
	go vet ./...

build:
	go build -o retention-sim ./cmd/retention-sim

demo:
	bash scripts/demo.sh

clean:
	rm -rf out
