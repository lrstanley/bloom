// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"math"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/hex"
)

// Where the parts of the sample are.
const (
	codeAt, textAt, waveAt = 0xb0, 0xe0, 0x120
	waves                  = 96
	loadedAt               = 0x400000
)

// machineCode writes the first line of the sample's text, and exits.
const machineCode = "\xb8\x01\x00\x00\x00" + // mov eax, 1 (write)
	"\xbf\x01\x00\x00\x00" + // mov edi, 1 (stdout)
	"\x48\x8d\x35\x1f\x10\x00\x00" + // lea rsi, [rip+0x101f]
	"\xba\x0e\x00\x00\x00" + // mov edx, 14
	"\x0f\x05" + // syscall
	"\xb8\x3c\x00\x00\x00" + // mov eax, 60 (exit)
	"\x31\xff" + // xor edi, edi
	"\x0f\x05" // syscall

// sample returns a small program for Linux, which says hello, and its parts.
func sample() ([]byte, []hex.Range) {
	size := uint64(waveAt + 4*waves)
	var b bytes.Buffer
	for _, part := range []any{
		elf.Header64{
			Ident: [elf.EI_NIDENT]byte{0x7f, 'E', 'L', 'F', byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT)},
			Type:  uint16(elf.ET_EXEC), Machine: uint16(elf.EM_X86_64), Version: uint32(elf.EV_CURRENT),
			Entry: loadedAt + codeAt, Phoff: 64, Ehsize: 64, Phentsize: 56, Phnum: 2, Shentsize: 64,
		},
		elf.Prog64{
			Type: uint32(elf.PT_LOAD), Flags: uint32(elf.PF_R | elf.PF_X), Off: 0,
			Vaddr: loadedAt, Paddr: loadedAt, Filesz: textAt, Memsz: textAt, Align: 0x1000,
		},
		elf.Prog64{
			Type: uint32(elf.PT_LOAD), Flags: uint32(elf.PF_R), Off: textAt,
			Vaddr: loadedAt + 0x1000 + textAt, Paddr: loadedAt + 0x1000 + textAt,
			Filesz: size - textAt, Memsz: size - textAt, Align: 0x1000,
		},
	} {
		_ = binary.Write(&b, binary.LittleEndian, part) // a buffer takes everything
	}
	data := make([]byte, size)
	copy(data, b.Bytes())
	copy(data[codeAt:], machineCode)
	copy(data[textAt:], "hello, bloom!\n\x00usage: hello [name]\x00caf\u00e9 \u273f\x00")
	for i := range waves {
		v := math.Float32bits(float32(math.Sin(float64(i) * math.Pi / 16)))
		binary.LittleEndian.PutUint32(data[waveAt+4*i:], v)
	}
	return data, append(header(), []hex.Range{
		{From: 64, To: 120, Label: "segment 1", Tone: style.Neutral},
		{From: 120, To: 176, Label: "segment 2", Tone: style.Info},
		{From: codeAt, To: codeAt + len(machineCode), Label: "code", Tone: style.Success},
		{From: textAt, To: textAt + 44, Label: "text", Tone: style.Warning},
	}...)
}

// header returns the parts of the header of a program of 64 bits.
func header() []hex.Range {
	return []hex.Range{
		{From: 0, To: 4, Label: "magic", Tone: style.Info},
		{From: 16, To: 18, Label: "type", Tone: style.Secondary},
		{From: 18, To: 20, Label: "machine", Tone: style.Neutral},
		{From: 24, To: 32, Label: "entry", Tone: style.Warning},
	}
}

// sections returns the parts of a file if it's a program for Linux, and otherwise none.
func sections(data []byte) []hex.Range {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	var rs []hex.Range
	if f.Class == elf.ELFCLASS64 {
		rs = header()
	}
	tones := []style.Tone{style.Info, style.Success, style.Secondary, style.Warning}
	for i, s := range f.Sections {
		if s.Type == elf.SHT_NOBITS || s.FileSize == 0 || s.Offset+s.FileSize > uint64(len(data)) {
			continue
		}
		rs = append(rs, hex.Range{
			From: int(s.Offset), To: int(s.Offset + s.FileSize), //nolint:gosec // they're within the data
			Label: s.Name, Tone: tones[i%len(tones)],
		})
	}
	return rs
}
