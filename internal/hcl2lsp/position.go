package hcl2lsp

import (
	"bytes"
	"unicode/utf8"

	"github.com/hashicorp/hcl/v2"
	"go.lsp.dev/protocol"
)

// Position converts an LSP position into an HCL position.
//
// LSP positions count UTF-16 code units by default, while HCL columns count
// bytes. Characters outside the Basic Multilingual Plane therefore need two
// UTF-16 code units but four bytes (or three for the surrogate pair only).
func Position(pos protocol.Position, src []byte) hcl.Pos {
	offset := ByteOffset(pos, src)
	lineStart := lineStartOffset(src, uint32(pos.Line))

	return hcl.Pos{
		Line:   int(pos.Line) + 1,
		Column: utf8.RuneCount(src[lineStart:offset]) + 1,
		Byte:   offset,
	}
}

// ByteOffset converts an LSP position into a byte offset in src.
func ByteOffset(pos protocol.Position, src []byte) int {
	lineStart := lineStartOffset(src, uint32(pos.Line))
	lineEnd := len(src)
	if idx := bytes.IndexByte(src[lineStart:], '\n'); idx >= 0 {
		lineEnd = lineStart + idx
	}

	offset := lineStart
	units := uint32(0)
	for offset < lineEnd && units < uint32(pos.Character) {
		r, size := utf8.DecodeRune(src[offset:lineEnd])
		offset += size
		if r >= 0x10000 {
			units += 2
		} else {
			units++
		}
	}

	return offset
}

// PositionFromHCL converts an HCL position into an LSP position, counting
// UTF-16 code units.
func PositionFromHCL(pos hcl.Pos, src []byte) protocol.Position {
	line := pos.Line
	if line < 1 {
		line = 1
	}

	byteOffset := pos.Byte
	if byteOffset < 0 || byteOffset > len(src) {
		byteOffset = len(src)
	}

	// HCL positions from the parser carry a rune-based column, not a byte
	// based one, so the line start is derived from the line number instead.
	lineStart := lineStartOffset(src, uint32(line-1))
	if lineStart > byteOffset {
		lineStart = byteOffset
	}

	return protocol.Position{
		Line:      uint32(line - 1),
		Character: utf16Len(src[lineStart:byteOffset]),
	}
}

// RangeFromHCL converts an HCL range into an LSP range, counting UTF-16 code
// units.
func RangeFromHCL(r hcl.Range, src []byte) protocol.Range {
	return protocol.Range{
		Start: PositionFromHCL(r.Start, src),
		End:   PositionFromHCL(r.End, src),
	}
}

// EndPosition returns the LSP position at the end of src.
func EndPosition(src []byte) protocol.Position {
	line := uint32(0)
	lineStart := 0
	for {
		idx := bytes.IndexByte(src[lineStart:], '\n')
		if idx < 0 {
			break
		}
		line++
		lineStart += idx + 1
	}

	return protocol.Position{
		Line:      line,
		Character: utf16Len(src[lineStart:]),
	}
}

// lineStartOffset returns the byte offset at which the given zero-based line
// starts. A line past the end of src resolves to the end of src.
func lineStartOffset(src []byte, line uint32) int {
	offset := 0
	for l := uint32(0); l < line; l++ {
		idx := bytes.IndexByte(src[offset:], '\n')
		if idx < 0 {
			return len(src)
		}
		offset += idx + 1
	}

	return offset
}

// utf16Len returns the number of UTF-16 code units needed to encode b.
func utf16Len(b []byte) uint32 {
	units := uint32(0)
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		b = b[size:]
		if r >= 0x10000 {
			units += 2
		} else {
			units++
		}
	}

	return units
}
