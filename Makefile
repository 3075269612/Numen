GO ?= go
BINARY ?= numen

.PHONY: build test vet fmt run serve docker-build docker-up docker-down clean

build:
	$(GO) build -o $(BINARY) ./cmd/numen

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w cmd internal

run:
	./$(BINARY) chat --session s1 --user u1 --message "你好"

serve:
	./$(BINARY) serve --addr 127.0.0.1:8787 --webui-config testdata/webui.json --reports-dir testdata/reports

docker-build:
	docker build -t numen:local .

docker-up:
	docker compose up --build

docker-down:
	docker compose down

clean:
	rm -f $(BINARY) $(BINARY).exe $(BINARY).exe~
