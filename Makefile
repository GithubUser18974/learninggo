# Developer commands. Requires Go and Docker.
# On Windows without make, run the commands shown in README.md directly.

TEST_DB_URL := postgres://test:test@127.0.0.1:55432/test?sslmode=disable
MIGRATIONS  := $(CURDIR)/migrations

.PHONY: fmt vet test test-race test-race-docker test-integration vuln check up down

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test ./...

# -race needs cgo (a C compiler). Without one locally, use test-race-docker.
test-race:
	go test -race ./...

test-race-docker:
	docker run --rm -v "$(CURDIR):/src" -w /src -e GOFLAGS=-buildvcs=false golang:1.27 go test -race ./...

# Starts a throwaway PostgreSQL, applies migrations, runs the integration
# tests and removes the container. The test database is TRUNCATED.
test-integration:
	-docker network create lg-test
	docker run -d --rm --name lg-test-pg --network lg-test -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test -p 127.0.0.1:55432:5432 postgres:16-alpine
	until docker exec lg-test-pg pg_isready -U test -d test; do sleep 1; done; sleep 2
	docker run --rm --network lg-test -v "$(MIGRATIONS):/migrations:ro" migrate/migrate:v4.18.1 -path=/migrations -database "postgres://test:test@lg-test-pg:5432/test?sslmode=disable" up
	TEST_DATABASE_URL="$(TEST_DB_URL)" go test -tags=integration -count=1 ./tests/integration/... ; status=$$?; docker stop lg-test-pg; docker network rm lg-test; exit $$status

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

check: fmt vet test vuln

up:
	docker compose up --build

down:
	docker compose down
