BIN := colony
INSTALL_DIR := $(HOME)/.local/bin

build:
	go build -o $(BIN) .

install: build
	ln -sf $(PWD)/$(BIN) $(INSTALL_DIR)/$(BIN)

web:
	pnpm -C web install --frozen-lockfile && pnpm -C web build

.PHONY: build install web
