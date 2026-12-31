# c
VERSION := $(shell git describe) x
export FOO = bar
.PHONY: build
build: main.go $(DEPS) ## Build
	@go build -o $@ "$<" $${HOME}
ifeq ($(OS),Windows)
endif
