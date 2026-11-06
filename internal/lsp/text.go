package lsp

import (
	"encoding/json"

	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
)

// didChangeParams mirrors the didChange notification. The protocol type uses a
// value for the change range, which cannot tell an omitted range (a full
// replacement) from a zero range (an insertion at the start of the file).
type didChangeParams struct {
	TextDocument   protocol.VersionedTextDocumentIdentifier `json:"textDocument"`
	ContentChanges []didChangeEvent                         `json:"contentChanges"`
}

type didChangeEvent struct {
	Range       *protocol.Range `json:"range,omitempty"`
	RangeLength uint32          `json:"rangeLength,omitempty"`
	Text        string          `json:"text"`
}

// parseDidChangeParams parses the raw notification and converts the changes
// into incremental text changes.
func parseDidChangeParams(raw []byte) (didChangeParams, []hcl2lsp.ContentChange, error) {
	params := didChangeParams{}
	if err := json.Unmarshal(raw, &params); err != nil {
		return params, nil, err
	}

	changes := make([]hcl2lsp.ContentChange, 0, len(params.ContentChanges))
	for _, change := range params.ContentChanges {
		changes = append(changes, hcl2lsp.ContentChange{
			Range: change.Range,
			Text:  change.Text,
		})
	}

	return params, changes, nil
}
