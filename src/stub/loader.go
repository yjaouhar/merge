package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// The merged file ends with this trailer:
//
//	"MERGEPAY" + off1 + size1 + off2 + size2
//
// All numbers are little-endian uint64.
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

// loadPayloads reads the loader itself and slices out the two programs
// described by the trailer.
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

// runPayload writes one embedded ELF into an anonymous file and executes it
// as a child process. Waiting here is what keeps bin1 output before bin2.
func runPayload(payload []byte, label string) int {
	f, err := newMemfd(label)
	if err != nil {
		f, err = os.CreateTemp("", "merge-"+label+"-")
		if err != nil {
			fmt.Fprintf(os.Stderr, "loader: %s: %v\n", label, err)
			return 1
		}
		defer os.Remove(f.Name())
	}
	defer f.Close()

	if _, err := f.Write(payload); err != nil {
		fmt.Fprintf(os.Stderr, "loader: %s: write: %v\n", label, err)
		return 1
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		fmt.Fprintf(os.Stderr, "loader: %s: seek: %v\n", label, err)
		return 1
	}

	// The child receives this file as fd 3, so /proc/self/fd/3 points to
	// the executable inside the child without leaving it on disk.
	proc, err := os.StartProcess("/proc/self/fd/3", []string{label}, &os.ProcAttr{
		Env:   os.Environ(),
		Files: []*os.File{os.Stdin, os.Stdout, os.Stderr, f},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "loader: %s: start: %v\n", label, err)
		return 1
	}

	state, err := proc.Wait()
	if err != nil {
		fmt.Fprintf(os.Stderr, "loader: %s: wait: %v\n", label, err)
		return 1
	}
	if state.Exited() {
		return state.ExitCode()
	}
	return 1
}

func newMemfd(name string) (*os.File, error) {
	nr := memfdSyscallNumber()
	if nr == 0 {
		return nil, fmt.Errorf("memfd_create unsupported on %s", runtime.GOARCH)
	}
	p, err := syscall.BytePtrFromString(name)
	if err != nil {
		return nil, err
	}
	fd, _, errno := syscall.Syscall(nr, uintptr(unsafe.Pointer(p)), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(uintptr(fd), name), nil
}

// Go's syscall package does not export this number on every Linux target.
func memfdSyscallNumber() uintptr {
	switch runtime.GOARCH {
	case "amd64":
		return 319
	case "arm64", "riscv64", "loong64":
		return 279
	case "s390x":
		return 350
	case "mips64", "mips64le":
		return 5314
	default:
		return 0
	}
}
