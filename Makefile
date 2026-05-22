.PHONY: all build build-rust build-go clean run test

BINARY_NAME=defi-scanner
RUST_DIR=./strategy
GO_DIR=.

all: build-rust build-go

build-rust:
	@echo "Building Rust strategy module..."
	@cd $(RUST_DIR) && cargo build --release
	@echo "Rust module built successfully."

build-go:
	@echo "Building Go application..."
	@CGO_LDFLAGS="-L$(RUST_DIR)/target/release -lstrategy" \
		CGO_ENABLED=1 \
		go build -o $(BINARY_NAME) $(GO_DIR)
	@echo "Go application built successfully."

build: build-rust build-go
	@echo "Build complete! Binary: $(BINARY_NAME)"

run: build
	@echo "Starting DeFi Scanner..."
	@./$(BINARY_NAME)

clean:
	@echo "Cleaning build artifacts..."
	@rm -f $(BINARY_NAME)
	@cd $(RUST_DIR) && cargo clean
	@echo "Clean complete."

test:
	@echo "Running tests..."
	@cd $(RUST_DIR) && cargo test
	@go test ./...
	@echo "Tests complete."

deps:
	@echo "Installing Go dependencies..."
	@go mod download
	@echo "Installing Rust dependencies..."
	@cd $(RUST_DIR) && cargo fetch
	@echo "Dependencies installed."

dev:
	@echo "Starting in development mode (using mock data)..."
	@go run $(GO_DIR)/main.go
