package lsp

import (
	"context"
	"errors"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/reference"
	"github.com/hashicorp/hcl/v2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
	"github.com/loczek/nomad-ls/internal/store"
)

// HandleTextDocumentDefinition resolves a reference under the cursor to the
// declaration it points at.
func (s *Service) HandleTextDocumentDefinition(ctx context.Context, params *protocol.DefinitionParams) ([]protocol.Location, error) {
	fileName, file, pos, err := s.textDocumentPosition(params.TextDocument, params.Position)
	if err != nil {
		return nil, err
	}

	dec := decoder.NewDecoder(&s.store)
	targets, err := dec.ReferenceTargetsForOriginAtPos(lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	}, fileName, pos)
	if err != nil {
		if isNoOriginFound(err) {
			return nil, nil
		}

		return nil, err
	}

	locations := make([]protocol.Location, 0, len(targets))
	for _, target := range targets {
		rng := target.Range
		if target.DefRangePtr != nil {
			rng = *target.DefRangePtr
		}

		locations = append(locations, s.location(target.Path.Path, rng))
	}

	return locations, nil
}

// HandleTextDocumentReferences returns every origin which points at the
// declaration under the cursor.
func (s *Service) HandleTextDocumentReferences(ctx context.Context, params *protocol.ReferenceParams) ([]protocol.Location, error) {
	fileName, file, pos, err := s.textDocumentPosition(params.TextDocument, params.Position)
	if err != nil {
		return nil, err
	}

	path := lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	}

	dec := decoder.NewDecoder(&s.store)
	origins := dec.ReferenceOriginsTargetingPos(path, fileName, pos)

	locations := make([]protocol.Location, 0, len(origins))
	seen := make(map[protocol.Location]struct{}, len(origins))

	for _, origin := range origins {
		location := s.location(origin.Path.Path, origin.Range)
		if _, ok := seen[location]; ok {
			continue
		}
		seen[location] = struct{}{}
		locations = append(locations, location)
	}

	if params.Context.IncludeDeclaration {
		pathCtx, err := s.store.PathContext(path)
		if err != nil {
			return nil, err
		}

		if targets, ok := pathCtx.ReferenceTargets.InnermostAtPos(fileName, pos); ok {
			for _, target := range targets {
				if target.RangePtr == nil {
					continue
				}

				location := s.location(fileName, *target.RangePtr)
				if _, ok := seen[location]; ok {
					continue
				}
				seen[location] = struct{}{}
				locations = append(locations, location)
			}
		}
	}

	return locations, nil
}

// textDocumentPosition loads the document and converts the protocol position
// into an HCL position.
func (s *Service) textDocumentPosition(document protocol.TextDocumentIdentifier, position protocol.Position) (string, *store.Document, hcl.Pos, error) {
	fileName := hcl2lsp.FileName(document)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return "", nil, hcl.Pos{}, err
	}

	return fileName, file, hcl2lsp.Position(position, file.Content()), nil
}

func (s *Service) location(fileName string, rng hcl.Range) protocol.Location {
	return protocol.Location{
		URI:   locationURI(fileName),
		Range: hcl2lsp.RangeFromHCL(rng, s.documentSource(fileName)),
	}
}

func locationURI(fileName string) protocol.DocumentURI {
	return protocol.DocumentURI(uri.File(fileName))
}

func isNoOriginFound(err error) bool {
	var noOrigin *reference.NoOriginFound

	return errors.As(err, &noOrigin)
}
