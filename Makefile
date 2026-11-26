.PHONY: install init migrate preview run fmt check test integration build
install:
	go mod download
init:
	python3 scripts/init-local.py
migrate:
	go run ./cmd/dateme -migrate
preview:
	go run ./cmd/dateme -preview
run:
	go run ./cmd/dateme
fmt:
	go fmt ./...
check:
	@test -z "$$(gofmt -l $$(git ls-files --cached --others --exclude-standard -- '*.go'))"
	go vet ./...
	go test ./...
test:
	go test ./...
integration:
	DATEME_MYSQL_TEST=1 go test ./internal/database ./internal/service -run 'Test(MySQLIntegration|ApplicationMySQLIntegration)' -count=1 -v
build:
	mkdir -p bin
	go build -trimpath -o bin/dateme ./cmd/dateme
