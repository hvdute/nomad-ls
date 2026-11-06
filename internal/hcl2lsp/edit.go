package hcl2lsp

import (
	"go.lsp.dev/protocol"
)

// ContentChange is one incremental text change. A nil Range means the change
// replaces the whole document.
type ContentChange struct {
	Range *protocol.Range
	Text  string
}

// ApplyContentChanges applies incremental changes to src in the order they are
// received, as required by the LSP specification.
func ApplyContentChanges(src []byte, changes []ContentChange) []byte {
	out := src

	for _, change := range changes {
		if change.Range == nil {
			out = []byte(change.Text)
			continue
		}

		out = applyChange(out, *change.Range, change.Text)
	}

	return out
}

func applyChange(src []byte, rng protocol.Range, text string) []byte {
	start := ByteOffset(rng.Start, src)
	end := ByteOffset(rng.End, src)

	if start > end {
		start, end = end, start
	}
	if start < 0 {
		start = 0
	}
	if end > len(src) {
		end = len(src)
	}
	if start > len(src) {
		start = len(src)
	}
	if end < start {
		end = start
	}

	result := make([]byte, 0, len(src)-(end-start)+len(text))
	result = append(result, src[:start]...)
	result = append(result, text...)
	result = append(result, src[end:]...)

	return result
}
