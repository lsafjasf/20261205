.PHONY: test vet build demo run serve verify clean

BIN := usageforecast

test:
	go test -count=1 ./...

vet:
	go vet ./...

build:
	go build -o $(BIN) .

demo:
	go run . run

run: demo

verify:
	go run . verify -dir data -config config

serve:
	go run . serve -addr :8080 -dir data -config config

clean:
	rm -rf data $(BIN)
