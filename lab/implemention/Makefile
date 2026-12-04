.PHONY: test race vet docker-build docker-e2e docker-up docker-down docker-logs docker-clean

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

docker-build:
	docker compose -f compose.yaml build

docker-e2e:
	docker compose -f compose.yaml -f compose.e2e.yaml up --build --abort-on-container-exit --exit-code-from e2e-test e2e-test

docker-e2e-build:
	docker build -f Dockerfile.e2e -t salix-implementation-e2e .

docker-image:
	docker build -f Dockerfile -t salix-implementation .

docker-up:
	docker compose -f compose.yaml up --build -d node-0 node-1 node-2 node-3

docker-down:
	docker compose -f compose.yaml down

docker-logs:
	docker compose -f compose.yaml logs -f node-0 node-1 node-2 node-3

docker-clean:
	docker compose -f compose.yaml down -v --remove-orphans
