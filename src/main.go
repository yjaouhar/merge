package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

const usage = "Usage: ./merge source-binary1 source-binary2 -o output-binary"

func main() {
	if len(os.Args) == 1 {
		fmt.Println("Welcome to the merge program.")
		fmt.Println(usage)
		return
	}

	if len(os.Args) != 5 || os.Args[3] != "-o" {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(1)
	}

	first, second := os.Args[1], os.Args[2]

	if err := elfEntry(first); err != nil {
		fail("cannot use %q: %v", first, err)
	}
	if err := elfEntry(second); err != nil {
		fail("cannot use %q: %v", second, err)
	}

	fmt.Println("both inputs are valid ELF64 x86-64 executables")
}

// elfEntry checks that path starts with a valid 64-bit little-endian x86-64
// ELF header.
func elfEntry(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() < 64 {
		return errors.New("too small to be an ELF64 file")
	}

	h := make([]byte, 64)
	if _, err := io.ReadFull(f, h); err != nil {
		return err
	}

	if !bytes.Equal(h[:4], []byte{0x7f, 'E', 'L', 'F'}) {
		return errors.New("bad ELF magic")
	}
	if h[4] != 2 {
		return errors.New("not an ELF64 file")
	}
	if h[5] != 1 {
		return errors.New("not a little-endian ELF file")
	}
	if machine := binary.LittleEndian.Uint16(h[18:20]); machine != 62 {
		return fmt.Errorf("unsupported machine %d, expected x86-64", machine)
	}

	return nil
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "merge: "+format+"\n", args...)
	os.Exit(1)
}
