package hcl2lsp

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"go.lsp.dev/protocol"
)

func TestByteOffsetCountsUTF16CodeUnits(t *testing.T) {
	// 'a' is one byte and one UTF-16 code unit, the emoji is four bytes and
	// two UTF-16 code units.
	src := []byte("a😀b")

	tests := []struct {
		name     string
		position protocol.Position
		want     int
	}{
		{name: "start", position: protocol.Position{Line: 0, Character: 0}, want: 0},
		{name: "before emoji", position: protocol.Position{Line: 0, Character: 1}, want: 1},
		{name: "after emoji", position: protocol.Position{Line: 0, Character: 3}, want: 5},
		{name: "after b", position: protocol.Position{Line: 0, Character: 4}, want: 6},
		{name: "past end", position: protocol.Position{Line: 0, Character: 100}, want: 6},
		{name: "line past end", position: protocol.Position{Line: 5, Character: 1}, want: 6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ByteOffset(tt.position, src); got != tt.want {
				t.Errorf("ByteOffset(%+v) = %d, want %d", tt.position, got, tt.want)
			}
		})
	}
}

func TestPositionFromHCLCountsUTF16CodeUnits(t *testing.T) {
	src := []byte("a😀b")

	tests := []struct {
		name string
		pos  hcl.Pos
		want protocol.Position
	}{
		{name: "start", pos: hcl.Pos{Line: 1, Column: 1, Byte: 0}, want: protocol.Position{Line: 0, Character: 0}},
		{name: "after emoji", pos: hcl.Pos{Line: 1, Column: 6, Byte: 5}, want: protocol.Position{Line: 0, Character: 3}},
		{name: "end", pos: hcl.Pos{Line: 1, Column: 7, Byte: 6}, want: protocol.Position{Line: 0, Character: 4}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PositionFromHCL(tt.pos, src); got != tt.want {
				t.Errorf("PositionFromHCL(%+v) = %+v, want %+v", tt.pos, got, tt.want)
			}
		})
	}
}

func TestPositionRoundTripsForNonBMP(t *testing.T) {
	src := []byte("job \"😀\" {\n  meta {\n    owner = \"é\"\n  }\n}\n")

	for _, pos := range []protocol.Position{
		{Line: 0, Character: 0},
		{Line: 0, Character: 7},
		{Line: 1, Character: 4},
		{Line: 2, Character: 12},
	} {
		hclPos := Position(pos, src)
		got := PositionFromHCL(hclPos, src)
		if got != pos {
			t.Errorf("round trip for %+v gave %+v (hcl %+v)", pos, got, hclPos)
		}
	}
}

func TestEndPosition(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want protocol.Position
	}{
		{name: "empty", src: "", want: protocol.Position{}},
		{name: "no trailing newline", src: "a😀b", want: protocol.Position{Line: 0, Character: 4}},
		{name: "trailing newline", src: "job {}\n", want: protocol.Position{Line: 1, Character: 0}},
		{name: "multiple lines", src: "a\nbé\n", want: protocol.Position{Line: 2, Character: 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EndPosition([]byte(tt.src)); got != tt.want {
				t.Errorf("EndPosition(%q) = %+v, want %+v", tt.src, got, tt.want)
			}
		})
	}
}

func TestRangeFromHCLUsesUTF16Columns(t *testing.T) {
	src := []byte("a😀b")

	// Column 2 is the start of the emoji (a byte offset of 1), column 6 is
	// the byte after it.
	got := RangeFromHCL(hcl.Range{
		Start: hcl.Pos{Line: 1, Column: 2, Byte: 1},
		End:   hcl.Pos{Line: 1, Column: 6, Byte: 5},
	}, src)

	want := protocol.Range{
		Start: protocol.Position{Line: 0, Character: 1},
		End:   protocol.Position{Line: 0, Character: 3},
	}
	if got != want {
		t.Errorf("RangeFromHCL = %+v, want %+v", got, want)
	}
}
