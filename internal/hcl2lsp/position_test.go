package hcl2lsp

import (
	"os"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/languages"
	"github.com/loczek/nomad-ls/internal/store"
	"go.lsp.dev/protocol"
)

const (
	GENERIC_NOMAD_FILE_PATH = "./testdata/generic.nomad.hcl"
)

func TestConvertProtocolPosition(t *testing.T) {
	hclFile := LoadSampleFile(GENERIC_NOMAD_FILE_PATH)

	// The fixture is ASCII, so the HCL byte offset for line 14, column 3 is
	// the number of bytes before that position.
	actualPos := hcl.Pos{Line: 14, Column: 3, Byte: 169}
	predictedPos := Position(protocol.Position{Line: 13, Character: 2}, hclFile.Bytes)

	if actualPos != predictedPos {
		t.Errorf("expected: %v, received: %v", actualPos, predictedPos)
	}
}

func LoadSampleFile(path string) *hcl.File {
	file, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}

	doc := store.NewDocument(languages.NomadJob)

	doc.ParseHCL(file, "name")

	return doc.HCL()
}
