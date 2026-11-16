package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const usage = "Usage: ./merge source-binary1 source-binary2 -o output-binary"

// The output file is built as:
//
//	[ loader ][ program 1 ][ program 2 ][ trailer ]
//
// Keep this layout in sync with stub/loader.go.
const (
	trailerMagic = "MERGEPAY"
	trailerSize  = 8 + 8*4
)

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

	first, second, output := os.Args[1], os.Args[2], os.Args[4]

	if err := elfEntry(first); err != nil {
		fail("cannot use %q: %v", first, err)
	}
	if err := elfEntry(second); err != nil {
		fail("cannot use %q: %v", second, err)
	}

	if err := buildMerged(output, first, second); err != nil {
		_ = os.Remove(output)
		fail("merge failed: %v", err)
	}

	fmt.Printf("%s and %s merged into %s successfully!\n", first, second, output)
}

// elfEntry checks that path starts with a valid 64-bit little-endian x86-64
// ELF header. The input files are never modified.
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

// buildMerged writes the output as:
//
//	loader + bin1 + bin2 + trailer
func buildMerged(output, first, second string) error {
	loaderPath, err := findLoader()
	if err != nil {
		return err
	}
	loader, err := os.ReadFile(loaderPath)
	if err != nil {
		return err
	}
	bin1, err := os.ReadFile(first)
	if err != nil {
		return err
	}
	bin2, err := os.ReadFile(second)
	if err != nil {
		return err
	}

	f, err := os.OpenFile(output, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := f.Write(loader); err != nil {
		return err
	}
	off1 := uint64(len(loader))
	if _, err := f.Write(bin1); err != nil {
		return err
	}
	off2 := off1 + uint64(len(bin1))
	if _, err := f.Write(bin2); err != nil {
		return err
	}

	trailer := make([]byte, trailerSize)
	copy(trailer[:8], trailerMagic)
	binary.LittleEndian.PutUint64(trailer[8:16], off1)
	binary.LittleEndian.PutUint64(trailer[16:24], uint64(len(bin1)))
	binary.LittleEndian.PutUint64(trailer[24:32], off2)
	binary.LittleEndian.PutUint64(trailer[32:40], uint64(len(bin2)))
	if _, err := f.Write(trailer); err != nil {
		return err
	}

	if err := f.Chmod(0o755); err != nil {
		return err
	}
	return nil
}

// findLoader looks for the loader binary next to merge or in src/.
func findLoader() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(self)
	candidates := []string{
		filepath.Join(dir, "loader"),
		filepath.Join(dir, "src", "loader"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("loader not found next to merge or in src/ (build it with: go build -o src/loader ./src/stub)")
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "merge: "+format+"\n", args...)
	os.Exit(1)
}
