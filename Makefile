GO ?= go

.PHONY: all build clean

all: build

build: src/loader
	$(GO) build -buildvcs=false -o merge ./src

src/loader: src/stub/loader.go
	$(GO) build -buildvcs=false -o src/loader ./src/stub

clean:
	rm -f merge src/loader
