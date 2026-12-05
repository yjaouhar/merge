GO ?= go

.PHONY: all build demo test clean

all: build demo

build: src/loader
	$(GO) build -buildvcs=false -o merge ./src

src/loader: src/stub/loader.go
	$(GO) build -buildvcs=false -o src/loader ./src/stub

demo: bin1 bin2

bin1: tests/bin1/program_1.go
	$(GO) build -buildvcs=false -o $@ $<

bin2: tests/bin2/bin2.go
	$(GO) build -buildvcs=false -o $@ $<

test: build demo
	./merge bin1 bin2 -o bin3
	{ ./bin1; ./bin2; } > /tmp/merge-expected.txt
	./bin3 > /tmp/merge-actual.txt
	diff -u /tmp/merge-expected.txt /tmp/merge-actual.txt
	@echo "OK: bin3 output matches bin1 + bin2"

clean:
	rm -f merge src/loader bin1 bin2 bin3 tests/bin1/program_1 tests/bin2/bin2 tests/bin3
