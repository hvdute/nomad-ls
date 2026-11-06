package lsp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"runtime/debug"
	"strings"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl/v2"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/config"
	"github.com/loczek/nomad-ls/internal/hcl2lsp"
	"github.com/loczek/nomad-ls/internal/languages"
	"github.com/loczek/nomad-ls/internal/nomad"
	"github.com/loczek/nomad-ls/internal/store"
	"github.com/loczek/nomad-ls/internal/validation"
)

func (s *Service) HandleInitialize(ctx context.Context, params *protocol.InitializedParams) (*InitializeResult, error) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil, errors.New("could not read build info")
	}

	s.logger.Info("initializing",
		slog.String("server", "nomad-ls"),
		slog.String("nomad_spec_version", nomad.SpecVersion),
		slog.String("nomad_spec_date", nomad.SpecDate),
	)

	return &InitializeResult{
		ServerInfo: &protocol.ServerInfo{
			Name:    "nomad-ls",
			Version: strings.TrimPrefix(info.Main.Version, "v"),
		},
		Capabilities: s.serverCapabilities(),
	}, nil
}

func (s *Service) HandleTextDocumentHover(ctx context.Context, params *protocol.HoverParams) (*protocol.Hover, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	hclFile := file.HCL()
	pos := hcl2lsp.Position(params.Position, hclFile.Bytes)

	dec := decoder.NewDecoder(&s.store)
	langPath := lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	}

	pathDec, err := dec.Path(langPath)
	if err != nil {
		return nil, err
	}

	hoverData, err := pathDec.HoverAtPos(ctx, fileName, pos)
	if err != nil {
		return nil, err
	}

	if hoverData == nil {
		return nil, nil
	}

	var hover = hcl2lsp.Hover(hoverData)

	return &hover, nil
}

func (s *Service) HandleTextDocumentSignatureHelp(ctx context.Context, params *protocol.SignatureHelpParams) (*protocol.SignatureHelp, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	hclFile := file.HCL()
	pos := hcl2lsp.Position(params.Position, hclFile.Bytes)

	dec := decoder.NewDecoder(&s.store)
	langPath := lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	}

	pathDec, err := dec.Path(langPath)
	if err != nil {
		return nil, err
	}

	signature, err := pathDec.SignatureAtPos(fileName, pos)
	if err != nil {
		return nil, err
	}

	if signature == nil {
		return nil, nil
	}

	var signatureHelp = hcl2lsp.Signature(signature)

	return &signatureHelp, nil
}

func (s *Service) HandleTextDocumentCompletion(ctx context.Context, params *protocol.CompletionParams) (*protocol.CompletionList, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	hclFile := file.HCL()
	pos := hcl2lsp.Position(params.Position, hclFile.Bytes)

	dec := decoder.NewDecoder(&s.store)
	langPath := lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	}

	pathDec, err := dec.Path(langPath)
	if err != nil {
		return nil, err
	}

	cands, err := pathDec.CompletionAtPos(ctx, fileName, pos)
	if err != nil {
		return nil, err
	}

	s.mu.RLock()
	snippetSupport := s.client.snippetSupport
	s.mu.RUnlock()

	completions := hcl2lsp.CompletionsWithSource(cands, snippetSupport, hclFile.Bytes)

	// Keep the resolve hook and the document path on the item so that a
	// completionItem/resolve request can enrich the item later.
	for i, candidate := range cands.List {
		if candidate.ResolveHook == nil {
			continue
		}
		completions[i].Data = CompletionResolveData{
			ResolveHook: candidate.ResolveHook,
			Path:        fileName,
		}
	}

	return &protocol.CompletionList{
		IsIncomplete: hcl2lsp.IsIncomplete(cands),
		Items:        completions,
	}, nil
}

// CompletionResolveData is stored on a completion item and sent back by the
// client on completionItem/resolve.
type CompletionResolveData struct {
	ResolveHook *lang.ResolveHook `json:"resolveHook,omitempty"`
	Path        string            `json:"path,omitempty"`
}

func (s *Service) HandleCompletionItemResolve(ctx context.Context, item *protocol.CompletionItem) (*protocol.CompletionItem, error) {
	data, ok := resolveData(item.Data)
	if !ok || data.ResolveHook == nil {
		return item, nil
	}

	dec := decoder.NewDecoder(&s.store)
	dec.SetContext(decoder.NewDecoderContext())

	resolved, err := dec.ResolveCandidate(ctx, decoder.UnresolvedCandidate{ResolveHook: data.ResolveHook})
	if err != nil {
		return nil, err
	}
	if resolved == nil {
		return item, nil
	}

	if resolved.Description.Value != "" {
		item.Documentation = protocol.MarkupContent{
			Kind:  protocol.Markdown,
			Value: resolved.Description.Value,
		}
	}
	if resolved.Detail != "" {
		item.Detail = resolved.Detail
	}

	src := s.documentSource(data.Path)
	for _, edit := range resolved.AdditionalTextEdits {
		item.AdditionalTextEdits = append(item.AdditionalTextEdits, protocol.TextEdit{
			Range:   hcl2lsp.RangeFromHCL(edit.Range, src),
			NewText: additionalCompletionText(edit, item.InsertTextFormat == protocol.InsertTextFormatSnippet),
		})
	}

	return item, nil
}

// resolveData decodes the data field of a completion item. The client sends
// the value back as generic JSON, so it cannot be type asserted directly.
func resolveData(value any) (CompletionResolveData, bool) {
	if data, ok := value.(CompletionResolveData); ok {
		return data, true
	}

	raw, err := json.Marshal(value)
	if err != nil {
		return CompletionResolveData{}, false
	}

	data := CompletionResolveData{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return CompletionResolveData{}, false
	}

	return data, true
}

func (s *Service) documentSource(fileName string) []byte {
	if fileName == "" {
		return nil
	}

	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil
	}

	return file.Content()
}

func additionalCompletionText(edit lang.TextEdit, snippetSupport bool) string {
	if snippetSupport && edit.Snippet != "" {
		return edit.Snippet
	}
	if edit.NewText != "" {
		return edit.NewText
	}

	return edit.Snippet
}

func (s *Service) HandleTextDocumentDidOpen(ctx context.Context, params *protocol.DidOpenTextDocumentParams) (*[]protocol.Diagnostic, error) {
	fileName := hcl2lsp.FileNameItem(params.TextDocument)
	src := []byte(params.TextDocument.Text)

	langID, err := languages.Detect(string(params.TextDocument.LanguageID), fileName, src)
	if err != nil {
		s.logger.Warn("unsupported document",
			slog.String("file", fileName),
			slog.String("language_id", string(params.TextDocument.LanguageID)),
			slog.String("error", err.Error()),
		)

		diags := []protocol.Diagnostic{unsupportedDocumentDiagnostic(err)}

		return &diags, nil
	}

	newFile := store.NewDocument(langID)
	newFile.SetVersion(params.TextDocument.Version)
	_, parseDiags := newFile.ParseHCL(src, fileName)
	file := s.store.AddFile(fileName, newFile)

	// A variable file can declare input variables for other documents, so
	// the index must see the open content before anything is revalidated.
	if s.refreshVariableIndex(fileName) {
		s.revalidateOtherDocuments(fileName)
	}

	diags, err := s.validateDocument(ctx, fileName, file, parseDiags)
	if err != nil {
		return nil, err
	}

	return &diags, nil
}

// unsupportedDocumentDiagnostic tells the user that nomad-ls does not know
// how to handle the document. It replaces the job diagnostics that an
// unknown file used to receive.
func unsupportedDocumentDiagnostic(err error) protocol.Diagnostic {
	return protocol.Diagnostic{
		Range: protocol.Range{
			Start: protocol.Position{Line: 0, Character: 0},
			End:   protocol.Position{Line: 0, Character: 0},
		},
		Severity: protocol.DiagnosticSeverityWarning,
		Source:   "nomad-ls",
		Message:  "nomad-ls: " + err.Error(),
	}
}

func (s *Service) HandleTextDocumentDidChange(ctx context.Context, params *protocol.DidChangeTextDocumentParams) (*[]protocol.Diagnostic, error) {
	changes := make([]hcl2lsp.ContentChange, 0, len(params.ContentChanges))
	for _, change := range params.ContentChanges {
		// The protocol type cannot distinguish an omitted range from a
		// zero range. Direct callers of this method therefore use the
		// conventional "zero range means full content" rule. The JSON-RPC
		// entry point parses the raw change instead and is exact.
		if change.Range == (protocol.Range{}) && change.RangeLength == 0 {
			changes = append(changes, hcl2lsp.ContentChange{Text: change.Text})
			continue
		}

		rangeCopy := change.Range
		changes = append(changes, hcl2lsp.ContentChange{Range: &rangeCopy, Text: change.Text})
	}

	fileName, file, parseDiags, err := s.applyTextDocumentChange(&params.TextDocument, changes)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, nil
	}

	diags, err := s.validateDocument(ctx, fileName, file, parseDiags)
	if err != nil {
		return nil, err
	}

	return &diags, nil
}

// applyTextDocumentChange stores the latest content of the document and
// returns the parse diagnostics together with the updated document.
func (s *Service) applyTextDocumentChange(document *protocol.VersionedTextDocumentIdentifier, changes []hcl2lsp.ContentChange) (string, *store.Document, hcl.Diagnostics, error) {
	if len(changes) == 0 {
		return "", nil, nil, nil
	}

	fileName := hcl2lsp.FileNameVersioned(*document)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return "", nil, nil, err
	}

	file.SetVersion(document.Version)
	_, diags := file.UpdateContent(fileName, func(src []byte) []byte {
		return hcl2lsp.ApplyContentChanges(src, changes)
	})

	// Variable declarations belong to the workspace, not to one document.
	// Keep the index in sync so that the documents referencing them are
	// validated against the edited values.
	if s.refreshVariableIndex(fileName) {
		s.revalidateOtherDocuments(fileName)
	}

	return fileName, file, diags, nil
}

func (s *Service) HandleTextDocumentDidSave(ctx context.Context, params *protocol.DidSaveTextDocumentParams) (*[]protocol.Diagnostic, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	var parseDiags hcl.Diagnostics
	if params.Text != "" {
		_, parseDiags = file.UpdateHCL([]byte(params.Text), fileName)
	}

	if s.refreshVariableIndex(fileName) {
		s.revalidateOtherDocuments(fileName)
	}

	diags, err := s.validateDocument(ctx, fileName, file, parseDiags)
	if err != nil {
		return nil, err
	}

	return &diags, nil
}

// validateDocument runs the full validation pipeline for one document:
// reference validation, the missing-declaration check and schema validation.
// The result is cached while the document, the workspace index, and the
// validator settings are unchanged.
func (s *Service) validateDocument(ctx context.Context, fileName string, file *store.Document, parseDiags hcl.Diagnostics) ([]protocol.Diagnostic, error) {
	documentRevision := file.Revision()
	referencesRevision := file.ReferencesRevision()
	indexRevision, settingsRevision := s.store.Revisions()

	s.mu.RLock()
	cached, cacheable := s.validations[fileName]
	s.mu.RUnlock()

	if cacheable && parseDiags == nil &&
		cached.documentRevision == documentRevision &&
		cached.referencesRevision == referencesRevision &&
		cached.indexRevision == indexRevision &&
		cached.settingsRevision == settingsRevision {
		return cached.diagnostics, nil
	}

	langPath := lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	}

	dec := decoder.NewDecoder(&s.store)
	dec.SetContext(decoder.NewDecoderContext())

	pathDec, err := dec.Path(langPath)
	if err != nil {
		return nil, err
	}

	if err := file.UpdateReferences(pathDec, fileName); err != nil {
		return nil, err
	}

	settings := s.currentSettings()

	diags := parseDiags

	if settings.Validation.References {
		pathContext, err := s.store.PathContext(langPath)
		if err != nil {
			return nil, err
		}

		originDiags := validation.UnreferencedOrigins(ctx, pathContext)
		for _, originDiag := range originDiags {
			diags = diags.Extend(originDiag)
		}
	}

	schemaDiags, err := pathDec.ValidateFile(ctx, fileName)
	if err != nil {
		return nil, err
	}

	if settings.Drivers.ConfigStrictness == config.StrictnessLoose {
		schemaDiags = filterDriverConfigDiagnostics(schemaDiags, file.HCL())
	}

	diags = diags.Extend(schemaDiags)

	s.logger.Debug("validated document",
		slog.String("file", fileName),
		slog.Int("diagnostics", len(diags)),
	)

	result := hcl2lsp.DiagnosticsWithSource(diags, file.Content())

	if parseDiags == nil && file.Revision() == documentRevision {
		s.mu.Lock()
		s.validations[fileName] = cachedValidation{
			documentRevision:   documentRevision,
			referencesRevision: file.ReferencesRevision(),
			indexRevision:      indexRevision,
			settingsRevision:   settingsRevision,
			diagnostics:        result,
		}
		s.mu.Unlock()
	}

	return result, nil
}

func (s *Service) HandleTextDocumentDidClose(ctx context.Context, params *protocol.DidCloseTextDocumentParams) error {
	fileName := hcl2lsp.FileName(params.TextDocument)
	wasVariableFile := s.store.IsVariableFile(fileName)

	s.store.RemoveFile(fileName)

	if wasVariableFile {
		// The document is gone, so the index must fall back to the file on
		// disk, and other documents may no longer see its declarations.
		if err := s.store.IndexFile(fileName); err != nil {
			s.store.RemoveIndexedFile(fileName)
		}
		s.revalidateOtherDocuments(fileName)
	}

	return nil
}

func (s *Service) HandleTextDocumentFormatting(ctx context.Context, params *protocol.DocumentFormattingParams) ([]protocol.TextEdit, error) {
	if !s.currentSettings().Formatting.Enabled {
		return nil, nil
	}

	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	src := file.Content()
	outBytes := formatSource(src, params.Options)

	var edits []protocol.TextEdit

	if !bytes.Equal(src, outBytes) {
		startPos := protocol.Position{Line: 0, Character: 0}
		endPos := hcl2lsp.EndPosition(src)

		edits = append(edits, protocol.TextEdit{
			Range: protocol.Range{
				Start: startPos,
				End:   endPos,
			},
			NewText: string(outBytes),
		})
	}

	return edits, nil
}
