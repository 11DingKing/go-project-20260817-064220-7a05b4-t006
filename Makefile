.PHONY: build run test fmt tidy verify clean example

BINARY := golddca

build:
	go build -o $(BINARY) ./cmd/golddca

run: build
	./$(BINARY) \
		-data examples/gold.csv \
		-total 120000 \
		-start 2018-01-01 \
		-end 2023-12-29 \
		-fee 0.005 \
		-schedules "week:1,month:1,month:3" \
		-workdir ./.work

example: build
	./$(BINARY) \
		-data examples/gold.csv \
		-total 60000 \
		-start 2019-01-01 \
		-end 2023-12-29 \
		-fee 0.003 \
		-schedules "month:1,month:3" \
		-workdir ./.work \
		-out ./.work/example.json

test:
	go test -timeout=120s -count=1 ./...

fmt:
	go fmt ./...

tidy:
	go mod tidy

verify: tidy
	go mod verify
	go list -mod=readonly -m all
	go build ./...
	go test -timeout=120s -count=1 ./...
