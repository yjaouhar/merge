GO ?= go

.PHONY: all build demo test clean

all: build

build: src/loader
	$(GO) build -buildvcs=false -o merge ./src

src/loader: src/stub/loader.go
	$(GO) build -buildvcs=false -o src/loader ./src/stub

demo: tests/bin1/program_1 tests/bin2/bin2

tests/bin1/program_1: tests/bin1/program_1.go
	$(GO) build -buildvcs=false -o $@ $<

tests/bin2/bin2: tests/bin2/bin2.go
	$(GO) build -buildvcs=false -o $@ $<

test: build demo
	./merge tests/bin1/program_1 tests/bin2/bin2 -o tests/bin3
	{ ./tests/bin1/program_1; ./tests/bin2/bin2; } > /tmp/merge-expected.txt
	./tests/bin3 > /tmp/merge-actual.txt
	diff -u /tmp/merge-expected.txt /tmp/merge-actual.txt
	@echo "OK: bin3 output matches bin1 + bin2"

clean:
	rm -f merge src/loader tests/bin1/program_1 tests/bin2/bin2 tests/bin3
