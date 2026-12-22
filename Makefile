-include .env

COMPOSE        = docker compose --env-file .env -f deploy/compose.yaml
MIGRATIONS_DIR = services/core/migrations
PAYMENT_DIR = services/payment/migrations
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

test:          
	go test -race ./...

psql:
	$(COMPOSE) exec postgres psql -U $(CORE_POSTGRES_USER) -d $(CORE_POSTGRES_DB)

migrate-create:
	$(if $(name),,$(error usage: make migrate-create name=create_users))
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

migrate-up:
	migrate -path $(MIGRATIONS_DIR) -database "$(CORE_DATABASE_URL)" up

migrate-down: 
	migrate -path $(MIGRATIONS_DIR) -database "$(CORE_DATABASE_URL)" down 1


INVENTORY_DB_URL      = postgres://$(CORE_POSTGRES_USER):$(CORE_POSTGRES_PASSWORD)@localhost:$(CORE_POSTGRES_PORT)/inventory?sslmode=disable
INVENTORY_TEST_DB_URL = postgres://$(CORE_POSTGRES_USER):$(CORE_POSTGRES_PASSWORD)@localhost:$(CORE_POSTGRES_PORT)/inventory_test?sslmode=disable

.PHONY: inventory-db-create inventory-migrate-up inventory-test-migrate-up run-inventory test-inventory

inventory-db-create:
	-$(COMPOSE) exec postgres psql -U $(CORE_POSTGRES_USER) -d $(CORE_POSTGRES_DB) -c "CREATE DATABASE inventory;"
	-$(COMPOSE) exec postgres psql -U $(CORE_POSTGRES_USER) -d $(CORE_POSTGRES_DB) -c "CREATE DATABASE inventory_test;"

inventory-migrate-up:
	@migrate -path services/inventory/migrations -database "$(INVENTORY_DB_URL)" up

inventory-test-migrate-up:
	@migrate -path services/inventory/migrations -database "$(INVENTORY_TEST_DB_URL)" up

run-inventory:
	go run ./services/inventory/cmd/inventory

test-inventory: export TEST_DATABASE_URL = $(INVENTORY_TEST_DB_URL)
test-inventory: inventory-test-migrate-up
	go test -race -v -count=1 ./services/inventory/...

.PHONY: payment-db-create payment-create payment-migrate-up payment-test-migrate-up run-payment test-payment

payment-db-create:
	-$(COMPOSE) exec postgres psql -U $(CORE_POSTGRES_USER) -d $(CORE_POSTGRES_DB) -c "CREATE DATABASE payment;"
	-$(COMPOSE) exec postgres psql -U $(CORE_POSTGRES_USER) -d $(CORE_POSTGRES_DB) -c "CREATE DATABASE payment_test;"

payment-create:
	$(if $(name),,$(error usage: make payment-create name=create_payment))
	migrate create -ext sql -dir $(PAYMENT_DIR) -seq $(name)

payment-migrate-up:
	@migrate -path $(PAYMENT_DIR) -database "$(PAYMENT_DB_URL)" up

payment-test-migrate-up:
	@migrate -path $(PAYMENT_DIR) -database "$(PAYMENT_TEST_DB_URL)" up

run-payment:
	go run ./services/payment/cmd/payment

test-payment: export TEST_DATABASE_URL = $(PAYMENT_TEST_DB_URL)
test-payment:
	go test -race -v -count=1 ./services/payment/...