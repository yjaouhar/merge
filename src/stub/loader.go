package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
)

// The merged file ends with this trailer:
//
//	"MERGEPAY" + off1 + size1 + off2 + size2
const (
	trailerMagic = "MERGEPAY"
	trailerSize  = 8 + 8*4
)

func main() {
	first, second, ok := loadPayloads()
	if !ok {
		fmt.Fprintln(os.Stderr, "loader: no MERGEPAY trailer found")
		os.Exit(1)
	}

	code1 := runPayload(first, "bin1")
	code2 := runPayload(second, "bin2")
	if code2 != 0 {
		os.Exit(code2)
	}
	os.Exit(code1)
}

// reads the loader itself and slices out the two programs
func loadPayloads() ([]byte, []byte, bool) {
	self, err := os.Executable()
	if err != nil {
		return nil, nil, false
	}
	data, err := os.ReadFile(self)
	if err != nil {
		return nil, nil, false
	}
	if len(data) < trailerSize {
		return nil, nil, false
	}

	tail := data[len(data)-trailerSize:]
	if string(tail[:8]) != trailerMagic {
		return nil, nil, false
	}

	off1 := binary.LittleEndian.Uint64(tail[8:16])
	size1 := binary.LittleEndian.Uint64(tail[16:24])
	off2 := binary.LittleEndian.Uint64(tail[24:32])
	size2 := binary.LittleEndian.Uint64(tail[32:40])
	total := uint64(len(data))

	if !insideFile(total, off1, size1) || !insideFile(total, off2, size2) {
		return nil, nil, false
	}
	return data[off1 : off1+size1], data[off2 : off2+size2], true
}

func insideFile(total, off, size uint64) bool {
	return off <= total && size <= total-off
}

// runPayload writes one embedded ELF to a temporary file, marks it
// executable, runs it, and removes it. cmd.Run() waits for the child, so the
func runPayload(payload []byte, label string) int {
	f, err := os.CreateTemp("", "merge-"+label+"-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "loader: %s: %v\n", label, err)
		return 1
	}
	path := f.Name()
	defer os.Remove(path)

	if _, err := f.Write(payload); err != nil {
		f.Close()
		fmt.Fprintf(os.Stderr, "loader: %s: write: %v\n", label, err)
		return 1
	}
	if err := f.Chmod(0o755); err != nil {
		f.Close()
		fmt.Fprintf(os.Stderr, "loader: %s: chmod: %v\n", label, err)
		return 1
	}
	if err := f.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "loader: %s: close: %v\n", label, err)
		return 1
	}

	cmd := exec.Command(path)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err = cmd.Run()
	if err == nil {
		return 0
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode()
	}
	fmt.Fprintf(os.Stderr, "loader: %s: %v\n", label, err)
	return 1
}
