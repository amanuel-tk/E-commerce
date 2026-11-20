-include .env

COMPOSE        = docker compose --env-file .env -f deploy/compose.yaml
MIGRATIONS_DIR = services/core/migrations
DB_URL         = postgres://$(CORE_POSTGRES_USER):$(CORE_POSTGRES_PASSWORD)@localhost:$(CORE_POSTGRES_PORT)/$(CORE_POSTGRES_DB)?sslmode=disable

.PHONY: up down reset logs ps run test psql \
        migrate-create migrate-up migrate-down

up: 
	$(COMPOSE) up -d

down:
	$(COMPOSE) down

reset:
	$(COMPOSE) down -v

logs:
	$(COMPOSE) logs -f

ps:
	$(COMPOSE) ps

run: 
	air

# test:          
# 	go test -race ./...

psql:
	$(COMPOSE) exec postgres psql -U $(CORE_POSTGRES_USER) -d $(CORE_POSTGRES_DB)

migrate-create:
	$(if $(name),,$(error usage: make migrate-create name=create_users))
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

migrate-up:
	migrate -path $(MIGRATIONS_DIR) -database "$(CORE_DATABASE_URL)" up

migrate-down: 
	migrate -path $(MIGRATIONS_DIR) -database "$(CORE_DATABASE_URL)" down 1

.PHONY: test-release

test-release: export TEST_DATABASE_URL = $(DB_URL)
test-release:
	go test -v -count=1 ./services/core/internal/inventory -run TestRelease