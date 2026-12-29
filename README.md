# retrogolib

[![CI](https://github.com/retroenv/retrogolib/actions/workflows/go.yaml/badge.svg?branch=main)](https://github.com/retroenv/retrogolib/actions/workflows/go.yaml)
[![Codecov](https://codecov.io/gh/retroenv/retrogolib/graph/badge.svg)](https://codecov.io/gh/retroenv/retrogolib)
[![Release](https://img.shields.io/github/v/release/retroenv/retrogolib)](https://github.com/retroenv/retrogolib/releases/latest)
[![Go Reference](https://pkg.go.dev/badge/github.com/retroenv/retrogolib.svg)](https://pkg.go.dev/github.com/retroenv/retrogolib)
[![License](https://img.shields.io/github/license/retroenv/retrogolib)](LICENSE)
![LLM assisted: human reviewed](https://img.shields.io/badge/LLM%20assisted-human%20reviewed-6f42c1)

A Go library of reusable components for retro-computing tools: emulators,
debuggers, disassemblers, and system-specific utilities.

## Features

* **CPU emulation** - Chip-8, 6502-family, and Z80 emulators
* **Static analysis** - x86 instruction definitions, known-bit analysis, and CPU transfer records
* **System emulation** - NES cartridge, mapper, and register support
* **Graphics and audio** - SDL3 rendering and PCM playback with SDL2 fallback
* **Cross-platform support** - CGO-free operation on Linux, macOS, and Windows
* **Small dependency footprint** - Go 1.26+ with three external dependencies

## Installation

Add the module to an existing Go project:

```bash
go get github.com/retroenv/retrogolib
```

Then import the package needed by your tool:

```go
import "github.com/retroenv/retrogolib/arch/cpu/cpu6502"
```

## Packages

    ├─ analysis                    fixed-width known-bit values and CPU transfer analysis
    │  └─ knownbits                fixed-width integers with known-zero and known-one bits
    ├─ app                         common application and service helpers
    │  ├─ buildinfo                release metadata, short labels and full version output
    │  ├─ config                   configuration loading, parsing, and persistence
    │  └─ log                      structured logging with log/slog
    ├─ arch                        shared architecture constants and types
    │  ├─ cpu
    │  │  ├─ analysis              local machine-transfer records and logical register views
    │  │  ├─ chip8                 Chip-8 virtual machine
    │  │  ├─ cpu6502               MOS 6502-family emulator, including NMOS and 65C02 variants
    │  │  ├─ x86                   Intel x86 instruction definitions from 8086 through 80486
    │  │  └─ z80                   Zilog Z80 emulator, including prefixed and undocumented opcodes
    │  ├─ memory                   number and address parsing, dumps and sample comparison
    │  └─ system/nes               Nintendo Entertainment System support
    │     ├─ cartridge             .nes header inspection, ROM loading and saving
    │     ├─ cheat                 Game Genie and hexadecimal cheat codes
    │     ├─ codedatalog           Raw FCEUX NES code/data logs
    │     ├─ controller            NES button names and masks
    │     ├─ fds                   Famicom Disk System image detection
    │     ├─ parameter             assembler-compatible instruction parameter formatting
    │     ├─ ppu                   visible nametables and tile pixels
    │     └─ register              NES memory-register constants
    ├─ assert                      test assertion helpers
    ├─ cli                         subcommands, aliases, global flags, and positional arguments
    │  ├─ shell                    interactive commands, completion and history
    │  └─ terminal                 binary streams, confirmation, progress and safe text output
    ├─ format                      data formats that do not depend on a specific system
    │  ├─ fattime                  dates and times of FAT directory entries
    │  ├─ rbf                      Quartus raw binary files for Cyclone II and Cyclone IV E FPGAs
    │  └─ rtc                      real-time clock dates and times in packed BCD
    ├─ host                        frame presentation, audio playback, and headless operation
    │  ├─ audio                    PCM formats and playback controls
    │  │  ├─ sdl2                  SDL2 audio backend
    │  │  └─ sdl3                  SDL3 audio backend
    │  ├─ gui                      GUI rendering interfaces
    │  │  ├─ internal/framebuffer  frame-buffer helpers for GUI backends
    │  │  ├─ sdl2                  SDL2 GUI backend
    │  │  └─ sdl3                  SDL3 GUI backend
    │  ├─ input                    keyboard and controller input helpers
    │  ├─ renderer                 types for audio and GUI backend selection
    │  └─ serial                   serial port access and enumeration
    ├─ internal                    shared dynamic-library, SDL subsystem, and renderer registry helpers
    ├─ mcp                         Model Context Protocol server for tools, resources, and prompts
    └─ set                         generic set data structures and operations

For package-level APIs and examples, see the [Go package documentation](https://pkg.go.dev/github.com/retroenv/retrogolib).
