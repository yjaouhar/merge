# Binary Binder — merging two ELF executables into one

> **Educational project only.** Use this tool exclusively on binaries you own or have explicit permission to modify. Do not use it on unauthorized systems or software.

This project contains two small Go programs:

| File | Role |
|---|---|
| `src/main.go` | the **binder**: reads arguments, validates the inputs, writes the merged file |
| `src/stub/loader.go` | the **loader**: a standalone stub that runs the two embedded programs |

The merged file is built as:

```text
bin3 = [ loader ][ bin1 ][ bin2 ][ trailer ]
```

`src/main.go` writes that file once. After that, `bin3` is self-contained: it uses the loader at its beginning, reads its own trailer, extracts both programs, and runs them in order.

---

## Explanation of the Binder

1. `merge` validates that both inputs are 64-bit little-endian x86-64 ELF executables.
2. It looks for the `loader` binary next to `merge`, or in `src/`.
3. It reads the loader, `bin1`, and `bin2`.
4. It writes a new file made of:
   - the bytes of the `loader`,
   - the bytes of the first program,
   - the bytes of the second program,
   - a fixed 40-byte trailer with the offset and size of each payload.
5. It marks the output executable (`chmod 0755`).

At runtime, the loader:

1. reads its own file (`os.Executable()` + `os.ReadFile`),
2. checks the last 40 bytes for the magic `MERGEPAY`,
3. slices out `bin1` and `bin2`,
4. copies each one into a temporary executable file,
5. runs it, waits for it to finish, then removes the file,
6. repeats for the second program.

The original programs are not rewritten. Their ELF headers stay intact; only the execution flow is added: *run A, wait, run B*.

Why this design:

- The binder and the loader are separated, so each file has one clear job.
- The merge is a simple append; no code generation and no compiler call at merge time.
- The output remains a valid ELF; Linux ignores trailing bytes after the loaded segments.
- The output works even if Go is not installed on the audit machine.

---

## Walkthrough

### 1. Build the loader and the binder

```bash
make build
```

### 2. Build the two demo programs

```bash
make demo
```

The first program prints `0` to `49`; the second prints `x + y =  9`.

### 3. See the usage message

```bash
$ ./merge
Welcome to the merge program.
Usage: ./merge source-binary1 source-binary2 -o output-binary
```

### 4. Merge

```bash
$ ./merge tests/bin1/program_1 tests/bin2/bin2 -o tests/bin3
tests/bin1/program_1 and tests/bin2/bin2 merged into tests/bin3 successfully!
```

### 5. Run the merged executable

```bash
$ ./tests/bin3
0
1
2
...
49
x + y =  9
```

Inside `bin3`, the loader finds both payloads, starts the first one, waits, then starts the second one. The exit code is the last non-zero child status, or `0` if both succeeded.

### Automated test

```bash
make test
```

It builds everything, runs the merge, and compares `bin3` output with the output of the two demo programs.

---

## Binary File Structure

### ELF64 header (64 bytes)

| Field | Offset | Size | Meaning |
|---|---:|---:|---|
| `e_ident[EI_MAG]` | `0x00` | 4 | `7f 45 4c 46` = `\x7fELF` |
| `e_ident[EI_CLASS]` | `0x04` | 1 | `2` = ELF64 |
| `e_ident[EI_DATA]` | `0x05` | 1 | `1` = little-endian |
| `e_machine` | `0x12` | 2 | `62` = x86-64 |
| `e_entry` | `0x18` | 8 | address of the first instruction |
| `e_phoff` | `0x20` | 8 | offset of the program header table |
| `e_shoff` | `0x28` | 8 | offset of the section header table |

### ELF file layout

```text
+---------------------------+
| ELF header        (64 B)  |
+---------------------------+
| Program headers           |  PT_LOAD, PT_INTERP, PT_DYNAMIC
+---------------------------+
| .text .rodata .data ...   |  segments loaded into memory
+---------------------------+
| Section header table      |
+---------------------------+
```

### Merged file layout

```text
+---------------------------+
| loader executable         |  built from src/stub/loader.go
+---------------------------+
| program 1 (bin1)          |  raw bytes, not modified
+---------------------------+
| program 2 (bin2)          |  raw bytes, not modified
+---------------------------+
| trailer (40 bytes)        |  offsets + sizes
+---------------------------+
```

Trailer format:

| Field | Size | Value |
|---|---:|---|
| magic | 8 | ASCII `MERGEPAY` |
| offset 1 | 8 | little-endian `uint64` |
| size 1 | 8 | little-endian `uint64` |
| offset 2 | 8 | little-endian `uint64` |
| size 2 | 8 | little-endian `uint64` |

The kernel maps only the segments described by the ELF program headers. Bytes appended after them are ignored, so `bin3` stays executable.

Useful inspection commands:

```bash
readelf -h tests/bin3
file tests/bin3
tail -c 40 tests/bin3 | od -An -tx1c
```

---

## Usage Instructions

Canonical usage from the assignment:

```text
$> ./bin1
Message from bin1

$> ./bin2
Message from bin2

$> ./merge
Welcome to the merge program.
Usage: ./merge source-binary1 source-binary2 -o output-binary

$> ./merge bin1 bin2 -o bin3
bin1 and bin2 merged into bin3 successfully!

$> ./bin3
Message from bin1
Message from bin2
```

The `tests/` folder uses a different pair of demo programs (numbers and a sum); `make test` checks their exact output.

Error cases are reported on `stderr` and return status `1`:

- wrong number of arguments or missing `-o` -> usage line;
- input not found -> `merge: cannot use "x": open x: no such file or directory`;
- input not ELF64 x86-64 -> `bad ELF magic`, `not an ELF64 file`, etc.;
- `loader` missing -> `merge: merge failed: loader not found ...`;
- output cannot be created -> `merge: merge failed: ...` and no partial output is kept.

### Requirements

- Linux.
- Go 1.20 or newer, only to build the loader, the binder and the examples.
- `binutils` (`readelf`) and `od` for the analysis part.

Merging itself does **not** need a compiler: it only reads and appends bytes.

### Project layout

```text
.
├── go.mod
├── src/
│   ├── main.go            # binder
│   ├── loader             # generated loader binary
│   └── stub/
│       └── loader.go      # loader: finds the trailer and runs both programs
├── Makefile
├── README.md
└── tests/
    ├── bin1/
    │   └── program_1.go
    └── bin2/
        └── bin2.go
```

---

## Ethical and Legal Report

### Ethical responsibilities

- Work only on files you created or on systems where you have written authorization.
- This is a teaching exercise about executable structure, not a tool for concealment.
- Do not use the technique to bundle malware, bypass antivirus, or modify software you do not own.
- Be transparent about what the tool does: it coordinates two programs, it does not alter their internal logic.

### Legal considerations

- Software is protected by copyright and often by a license agreement. Modifying or redistributing someone else's binary can breach that license.
- Circumventing technical protection measures may be prohibited.
- Unauthorized access to or modification of systems can violate computer-misuse laws in many jurisdictions.
- Redistributing a merged binary that contains third-party code means you are redistributing that code.

### Recommendations for securing executables against tampering

1. Code signing and verification of signatures before execution.
2. Cryptographic hashes (SHA-256) plus a signed manifest.
3. Secure Boot and measured boot to trust the chain from firmware to application.
4. Reproducible builds so a released binary can be rebuilt and compared.
5. Least privilege and sandboxing.
6. Runtime integrity checks for critical applications.

---

## Disclaimer

This project is for educational purposes only. Unauthorized use of these techniques is prohibited and may be illegal.
