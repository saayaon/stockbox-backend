BINARY := bin/api
CMD    := ./cmd/api
IMAGE  := stockbox-backend

.PHONY: build run migrate admin test test-integration vet fmt tidy keygen docker help

help:
	@echo "build             build $(BINARY)"
	@echo "run               build, then serve the API"
	@echo "migrate           apply database migrations"
	@echo "admin             create the first admin: make admin PHONE=98765xxxxx NAME='Owner'"
	@echo "keygen            print a new JWT_SIGNING_KEY"
	@echo "test              run unit tests"
	@echo "test-integration  run end-to-end tests against a disposable database"
	@echo "fmt vet tidy      formatting, vet and go.mod tidy"
	@echo "docker            build the container image"

build:
	go build -o $(BINARY) $(CMD)

run: build
	./$(BINARY) serve

migrate: build
	./$(BINARY) migrate

admin: build
	./$(BINARY) admin create -phone "$(PHONE)" -name "$(NAME)"

test:
	go test ./...

# Needs a disposable PostgreSQL database; every table in it is dropped.
#   STOCKBOX_TEST_DATABASE_URL=postgres://user:pass@localhost:5432/stockbox_test?sslmode=disable make test-integration
test-integration:
	go test -count=1 -tags=integration ./tests/...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

tidy:
	go mod tidy

keygen:
	@go run $(CMD) keygen

docker:
	docker build -f deployments/Dockerfile -t $(IMAGE) .
