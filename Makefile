# 1. Include file .env secara otomatis jika file tersebut ada
ifneq (,$(wildcard ./.env))
    include ./.env
    export
endif

run:
	go run cmd/api/main.go

seed:
	go run cmd/seed/main.go

# sqlc
sqlc-generate:
	rm -rf internal/shared/db/sqlc
	sqlc generate

sqlc-verify:
	sqlc verify

# migrations
migrate-up:
	migrate -path internal/shared/db/migrations -database "$(DATABASE_URL)" up

migrate-down:
	migrate -path internal/shared/db/migrations -database "$(DATABASE_URL)" down

migrate-create:
	migrate create -ext sql -dir internal/shared/db/migrations -seq $(name)
