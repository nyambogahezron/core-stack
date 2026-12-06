.PHONY: help workspace fmt test compose-up compose-down

help:
	@echo "CallStack development targets"
	@echo "  workspace   - Display Go workspace settings"
	@echo "  fmt         - Run Go formatting (once modules contain source)"
	@echo "  test        - Run tests across Go modules"
	@echo "  compose-up  - Start foundational infrastructure"
	@echo "  compose-down- Stop foundational infrastructure"

workspace:
	@go work sync

fmt:
	@echo "No Go source exists yet"

test:
	@go test ./...

compose-up:
	@docker compose up -d

compose-down:
	@docker compose down
