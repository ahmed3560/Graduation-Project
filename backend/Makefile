.PHONY: build test run up down migrate-up migrate-down migrate-version api-lint mock api-types

build:
	go build -o bin/api ./cmd/api && go build -o bin/worker ./cmd/worker && go build -o bin/migrate ./cmd/migrate

test:
	go vet ./... && go test ./...

run:
	go run ./cmd/api

up:
	docker compose up -d --build

down:
	docker compose down

# Needs DATABASE_URL in the environment.
migrate-up:
	go run ./cmd/migrate up

# Usage: make migrate-down N=1
migrate-down:
	go run ./cmd/migrate down $(N)

migrate-version:
	go run ./cmd/migrate version

# Lints the OpenAPI spec with the same pinned Redocly version as CI.
api-lint:
	npx --yes @redocly/cli@2.87.0 lint api/openapi.yaml

# Serves fake responses from the OpenAPI spec on http://localhost:4010.
# Use it from the web app with VITE_PROXY_TARGET=http://localhost:4010.
# Without make (Windows): cd web && npm run mock
mock:
	npx --yes @stoplight/prism-cli@5.16.0 mock -p 4010 api/openapi.yaml

# Regenerates web/src/api/generated/schema.d.ts from the spec. Commit the result.
# Without make (Windows): cd web && npm run api:types
api-types:
	cd ../web && npm run api:types
