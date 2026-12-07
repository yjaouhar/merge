# Binary Binder — merging two ELF executables into one

> **Educational project only.** Use this tool exclusively on binaries you own or have explicit permission to modify. Do not use it on unauthorized systems or software.

This project contains two small Go programs:

| File | Role |
|---|---|
| `src/main.go` | the **binder**: reads arguments, validates the inputs, writes the merged file |
| `src/stub/loader.go` | the **loader**: a standalone stub that runs the two embedded programs |

The merged file is simply:

```text
bin3 = [ loader ][ bin1 ][ bin2 ][ trailer ]
```

`src/main.go` prepares that file once. After that, `bin3` is self-contained: it uses the loader code at its beginning, reads its own trailer, extracts both programs, and runs them in order.

---

## Explanation of the Binder

1. `merge` validates that both inputs are 64-bit little-endian x86-64 ELF executables.
2. It locates the `loader` binary:
   - next to the `merge` executable,
   - or in `src/loader`,
   - or at the path given by the `MERGE_LOADER` environment variable.
3. It reads the loader, `bin1`, and `bin2`.
4. It writes a new file:
   - the bytes of the `loader`,
   - the bytes of the first program,
   - the bytes of the second program,
   - a fixed 40-byte **trailer** with the offset and size of each payload.
5. It marks the output executable (`chmod 0755`).

At runtime, the loader:

1. reads its own file (`os.Executable()` + `os.ReadFile`),
2. checks the last 40 bytes for the trailer magic `MERGEPAY`,
3. slices out `bin1` and `bin2`,
4. writes each one to a temporary file and marks it executable,
5. runs it with `exec.Command`, waits for it to finish, then removes the file,
6. repeats for the second program.

The original programs are not rewritten. Their `e_entry` and their ELF headers stay intact. What we add is the execution flow: *run A, wait, run B*.

Why this design:

- The binder and the loader are separated, so each file has one clear job.
- The merge is a simple append; no code generation and no compiler call at merge time.
- The output remains a valid ELF; Linux ignores trailing bytes after the loaded segments.
- The output works even if Go is not installed on the audit machine.
- The loader stays simple: `os.CreateTemp` + `exec.Command`, with automatic cleanup.

---

## Walkthrough

### 1. Build the loader and the binder

```bash
make build
```

This runs:

```bash
go build -buildvcs=false -o src/loader ./src/stub
go build -buildvcs=false -o merge ./src
```

`loader` is looked up next to `merge` or in `src/`. You can also set `MERGE_LOADER=/path/to/loader`.

### 2. Build the two demo programs

```bash
make demo
```

This is equivalent to:

```bash
go build -buildvcs=false -o bin1 tests/bin1/program_1.go
go build -buildvcs=false -o bin2 tests/bin2/bin2.go
```

The first program prints `Message from bin1`; the second prints `Message from bin2` (same messages as the assignment example).

### 3. See the usage message

```bash
$ ./merge
Welcome to the merge program.
Usage: ./merge source-binary1 source-binary2 -o output-binary
```

### 4. Merge

```bash
$ ./merge bin1 bin2 -o bin3
bin1 and bin2 merged into bin3 successfully!
```

At this moment `merge`:

1. Checks `argc == 5` and that `argv[3]` is `-o`.
2. Opens both inputs and reads the first 64 bytes of each.
3. Verifies `\x7fELF`, `EI_CLASS = 2`, `EI_DATA = 1`, `e_machine = 62`.
4. Finds and reads the `loader` binary.
5. Creates the output and writes, in order: `loader`, `bin1`, `bin2`, trailer.
6. Sets mode `0755` and prints the success line.

### 5. Run the merged executable

```bash
$ ./bin3
Message from bin1
Message from bin2
```

Inside `bin3`:

1. The loader's `loadPayloads()` reads its own file.
2. It checks the last 40 bytes, validates `MERGEPAY`, and bounds-checks both offsets.
3. `runPayload(bin1, "bin1")` creates a temporary file, writes the bytes, and marks it `0755`.
4. `exec.Command(path).Run()` starts the first child and waits for it.
5. The temporary file is removed with `defer os.Remove(path)`.
6. The same happens for `bin2`.
7. The loader exits with the last non-zero child status (or `0` if both succeeded).

### Automated test

```bash
make test
```

It builds the loader, the binder and the demo programs, runs the merge, and checks that `bin3` prints exactly `Message from bin1` followed by `Message from bin2`.

---

## Binary File Structure

### ELF64 header (64 bytes)

The binder validates the beginning of the header:

| Field | Offset | Size | Meaning |
|---|---:|---:|---|
| `e_ident[EI_MAG]` | `0x00` | 4 | `7f 45 4c 46` = `\x7fELF` |
| `e_ident[EI_CLASS]` | `0x04` | 1 | `2` = ELF64 |
| `e_ident[EI_DATA]` | `0x05` | 1 | `1` = little-endian |
| `e_type` | `0x10` | 2 | `ET_EXEC` or `ET_DYN` (PIE) |
| `e_machine` | `0x12` | 2 | `62` = x86-64 |
| `e_version` | `0x14` | 4 | `1` |
| `e_entry` | `0x18` | 8 | address of the first instruction |
| `e_phoff` | `0x20` | 8 | offset of program header table |
| `e_shoff` | `0x28` | 8 | offset of section header table |
| `e_ehsize` | `0x34` | 2 | `64` |
| `e_phentsize` | `0x36` | 2 | `56` |
| `e_phnum` | `0x38` | 2 | number of program headers |
| `e_shentsize` | `0x3a` | 2 | `64` |
| `e_shnum` | `0x3c` | 2 | number of sections |

### ELF file layout

```text
+---------------------------+
| ELF header        (64 B)  |  e_entry, e_phoff, e_shoff
+---------------------------+
| Program headers  (56 B ×N)|  PT_LOAD, PT_INTERP, PT_DYNAMIC
+---------------------------+
| .interp .text .rodata     |  segments loaded into memory
| .data .bss .dynamic ...   |
+---------------------------+
| Section header table      |  used by the linker, not by the loader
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

The kernel maps only the segments described by the ELF program headers. Bytes appended after them are ignored by the loader, so `bin3` stays executable. The loader reads the trailer itself with `os.ReadFile(os.Executable())`.

### Execution flow of a normal ELF

```text
kernel -> reads ELF header -> maps PT_LOAD segments -> reads PT_INTERP
       -> dynamic loader resolves libc -> jumps to e_entry
       -> _start -> runtime init -> main -> puts -> exit
```

In this project the flow happens once for `bin3` (the loader) and then again for each embedded program. The merged file is itself just another Go ELF; the difference is that its `main` launches two children.

Useful inspection commands:

```bash
readelf -h bin3     # confirm the merged output is a valid ELF
file bin3
tail -c 40 bin3 | od -An -tx1c   # inspect the trailer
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

The demo programs in `tests/` print the same messages as the assignment example (`Message from bin1`, `Message from bin2`). `make demo` builds them as `./bin1` and `./bin2`, and `make test` checks their exact output.

Error cases are reported on `stderr` and return status `1`:

- wrong number of arguments or missing `-o` -> usage line;
- input not found -> `merge: cannot use "x": open x: no such file or directory`;
- input not ELF64 x86-64 -> `bad ELF magic`, `not an ELF64 file`, etc.;
- `loader` missing -> `merge: merge failed: loader not found next to merge or in src/ (build it with: go build -o src/loader ./src/stub)`;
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
│   ├── main.go            # binder: arguments, validation, output
│   ├── loader             # generated loader binary
│   └── stub/
│       └── loader.go      # loader: finds the trailer and runs both programs
├── Makefile
├── README.md
├── bin1                   # generated by make demo, prints Message from bin1
├── bin2                   # generated by make demo, prints Message from bin2
├── bin3                   # generated by make test
└── tests/
    ├── bin1/
    │   └── program_1.go   # source of bin1
    └── bin2/
        └── bin2.go        # source of bin2
```

---

## Ethical and Legal Report

### Ethical responsibilities

- Work only on files you created or on systems where you have written authorization.
- This is a teaching exercise about executable structure, not a tool for concealment.
- Do not use the technique to bundle malware, bypass antivirus, trojanize third-party software, or modify software you do not own.
- Be transparent with the stakeholders about what the tool does: it coordinates two programs, it does not alter their internal logic.

### Legal considerations

- Software is protected by copyright and often by a license agreement (EULA). Modifying or redistributing someone else's binary can breach that license.
- Circumventing technical protection measures may be prohibited (for example DMCA §1201 in the US and equivalent rules elsewhere).
- Unauthorized access to or modification of systems can violate computer-misuse laws in many jurisdictions, including local Moroccan law.
- Redistributing a merged binary that contains third-party code means you are redistributing that code; you must respect its license terms.

### Recommendations for securing executables against tampering

1. **Code signing** and verification of signatures before execution.
2. **Cryptographic hashes** (SHA-256) plus a signed manifest/SBOM to detect changes.
3. **Secure Boot** and measured boot (TPM) to trust the chain from firmware to application.
4. **Reproducible builds** so a released binary can be independently rebuilt and compared.
5. **Least privilege and sandboxing** so a modified binary cannot escalate.
6. **Runtime integrity checks** for critical applications, with a secure update channel.
7. Treat obfuscation/anti-debug only as defence in depth, not as a security control.

### Role-play notes (Binary Analyst presentation)

A short structure for the stakeholder session:

1. **What we built** — a binder that merges two ELF64 programs into one executable.
2. **How it works** — a separate loader stub is prepended, both programs are appended, and a trailer stores their offsets.
3. **Demo** — run `./merge bin1 bin2 -o bin3` then `./bin3`.
4. **Risks** — dual-use nature, license and authorization concerns, tampering.
5. **Mitigations** — signing, hashes, Secure Boot, sandboxing, reproducible builds.

---

## Disclaimer

This project is for educational purposes only. Unauthorized use of these techniques is prohibited and may be illegal.
