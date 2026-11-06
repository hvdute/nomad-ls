package lsp

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/reference"
	"github.com/hashicorp/hcl/v2"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
)

// hclIdentifier matches the names that can be declared by an HCL address.
var hclIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// HandleTextDocumentPrepareRename reports whether the position can be renamed
// and which range the new name would replace.
func (s *Service) HandleTextDocumentPrepareRename(ctx context.Context, params *protocol.PrepareRenameParams) (*protocol.Range, error) {
	fileName, file, pos, err := s.textDocumentPosition(params.TextDocument, params.Position)
	if err != nil {
		return nil, err
	}

	pathCtx, err := s.store.PathContext(lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	})
	if err != nil {
		return nil, err
	}

	rng, ok := renameRange(pathCtx, fileName, pos)
	if !ok {
		return nil, errors.New("this position cannot be renamed")
	}

	result := hcl2lsp.RangeFromHCL(rng, file.Content())

	return &result, nil
}

// HandleTextDocumentRename renames the declaration under the cursor and every
// reference to it.
func (s *Service) HandleTextDocumentRename(ctx context.Context, params *protocol.RenameParams) (*protocol.WorkspaceEdit, error) {
	if !hclIdentifier.MatchString(params.NewName) {
		return nil, fmt.Errorf("%q is not a valid name", params.NewName)
	}

	fileName, file, pos, err := s.textDocumentPosition(params.TextDocument, params.Position)
	if err != nil {
		return nil, err
	}

	path := lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	}

	pathCtx, err := s.store.PathContext(path)
	if err != nil {
		return nil, err
	}

	targets, ok := renameTargets(pathCtx, fileName, pos)
	if !ok {
		return nil, errors.New("this position cannot be renamed")
	}

	changes, err := s.renameEdits(ctx, path, targets, params.NewName)
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		return nil, errors.New("nothing to rename at this position")
	}

	return &protocol.WorkspaceEdit{Changes: changes}, nil
}

// renameRange returns the range that prepareRename may replace.
func renameRange(pathCtx *decoder.PathContext, fileName string, pos hcl.Pos) (hcl.Range, bool) {
	origins, ok := pathCtx.ReferenceOrigins.AtPos(fileName, pos)
	if ok {
		for _, origin := range origins {
			matchable, ok := origin.(reference.MatchableOrigin)
			if !ok || !renamableAddress(matchable.Address()) {
				continue
			}

			return lastStepRange(origin.OriginRange(), matchable.Address()), true
		}
	}

	targets, ok := pathCtx.ReferenceTargets.InnermostAtPos(fileName, pos)
	if !ok {
		return hcl.Range{}, false
	}

	for _, target := range targets {
		address := targetAddress(target)
		if !renamableAddress(address) {
			continue
		}

		rng := declarationRange(target)
		if rng == nil || !rng.ContainsPos(pos) {
			continue
		}

		return *rng, true
	}

	return hcl.Range{}, false
}

// renameTargets returns the targets whose declaration the position refers to
// or contains.
func renameTargets(pathCtx *decoder.PathContext, fileName string, pos hcl.Pos) (reference.Targets, bool) {
	origins, ok := pathCtx.ReferenceOrigins.AtPos(fileName, pos)
	if ok {
		targets := make(reference.Targets, 0)
		matched := false

		for _, origin := range origins {
			matchable, ok := origin.(reference.MatchableOrigin)
			if !ok || !renamableAddress(matchable.Address()) {
				continue
			}
			matchedTargets, ok := pathCtx.ReferenceTargets.Match(matchable)
			if !ok {
				continue
			}
			matched = true
			targets = append(targets, matchedTargets...)
		}

		if matched {
			return targets, true
		}
	}

	targets, ok := pathCtx.ReferenceTargets.InnermostAtPos(fileName, pos)
	if !ok {
		return nil, false
	}

	result := make(reference.Targets, 0, len(targets))
	for _, target := range targets {
		if !renamableAddress(targetAddress(target)) {
			continue
		}

		rng := declarationRange(target)
		if rng == nil || !rng.ContainsPos(pos) {
			continue
		}

		result = append(result, target)
	}

	return result, len(result) > 0
}

// renameEdits collects the declaration and origin edits for every target.
func (s *Service) renameEdits(ctx context.Context, path lang.Path, targets reference.Targets, newName string) (map[protocol.DocumentURI][]protocol.TextEdit, error) {
	changes := make(map[protocol.DocumentURI][]protocol.TextEdit)
	seen := make(map[string]struct{})

	add := func(fileName string, rng hcl.Range) {
		key := fmt.Sprintf("%s|%d:%d-%d:%d", fileName, rng.Start.Line, rng.Start.Column, rng.End.Line, rng.End.Column)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}

		documentURI := locationURI(fileName)
		changes[documentURI] = append(changes[documentURI], protocol.TextEdit{
			Range:   hcl2lsp.RangeFromHCL(rng, s.documentSource(fileName)),
			NewText: newName,
		})
	}

	for _, target := range targets {
		rng := declarationRange(target)
		if rng == nil {
			continue
		}
		add(path.Path, *rng)

		for _, originPath := range s.store.Paths(ctx) {
			pathCtx, err := s.store.PathContext(originPath)
			if err != nil {
				continue
			}

			origins := pathCtx.ReferenceOrigins.Match(originPath, target, path)
			for _, origin := range origins {
				matchable, ok := origin.(reference.MatchableOrigin)
				if !ok {
					continue
				}
				add(origin.OriginRange().Filename, lastStepRange(origin.OriginRange(), matchable.Address()))
			}
		}
	}

	return changes, nil
}

// targetAddress returns the address the target is declared under.
func targetAddress(target reference.Target) lang.Address {
	if len(target.Addr) > 0 {
		return target.Addr
	}

	return target.LocalAddr
}

// declarationRange returns the range that holds the declared name.
func declarationRange(target reference.Target) *hcl.Range {
	if target.DefRangePtr != nil {
		return target.DefRangePtr
	}

	return target.RangePtr
}

// renamableAddress reports whether the address is a var or local reference.
func renamableAddress(address lang.Address) bool {
	if len(address) < 2 {
		return false
	}

	root := address[0].String()

	return root == "var" || root == "local"
}

// lastStepRange returns the range of the last address step inside a traversal
// range.
func lastStepRange(rng hcl.Range, address lang.Address) hcl.Range {
	if len(address) == 0 {
		return rng
	}

	name := addressStepName(address[len(address)-1])
	if len(name) == 0 || rng.End.Byte-len(name) < rng.Start.Byte {
		return rng
	}

	return hcl.Range{
		Filename: rng.Filename,
		Start: hcl.Pos{
			Line:   rng.End.Line,
			Column: rng.End.Column - len(name),
			Byte:   rng.End.Byte - len(name),
		},
		End: rng.End,
	}
}

func addressStepName(step lang.AddressStep) string {
	stringValue := step.String()
	if len(stringValue) > 1 && stringValue[0] == '.' {
		return stringValue[1:]
	}

	return stringValue
}
