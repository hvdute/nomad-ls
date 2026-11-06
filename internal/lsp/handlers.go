package lsp

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"strings"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
	"github.com/loczek/nomad-ls/internal/languages"
	"github.com/loczek/nomad-ls/internal/nomad"
	"github.com/loczek/nomad-ls/internal/store"
	"github.com/loczek/nomad-ls/internal/validation"
)

func (s *Service) HandleInitialize(ctx context.Context, params *protocol.InitializedParams) (*protocol.InitializeResult, error) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil, errors.New("could not read build info")
	}

	s.logger.Info("initializing",
		slog.String("server", "nomad-ls"),
		slog.String("nomad_spec_version", nomad.SpecVersion),
		slog.String("nomad_spec_date", nomad.SpecDate),
	)

	return &protocol.InitializeResult{
		ServerInfo: &protocol.ServerInfo{
			Name:    "nomad-ls",
			Version: strings.TrimPrefix(info.Main.Version, "v"),
		},
		Capabilities: protocol.ServerCapabilities{
			CompletionProvider: &protocol.CompletionOptions{},
			HoverProvider:      &protocol.HoverOptions{},
			TextDocumentSync: &protocol.TextDocumentSyncOptions{
				Change:    protocol.TextDocumentSyncKindFull,
				OpenClose: true,
				Save:      &protocol.SaveOptions{},
			},
			SignatureHelpProvider: &protocol.SignatureHelpOptions{
				TriggerCharacters:   []string{"(", ","},
				RetriggerCharacters: []string{")"},
			},
			DocumentFormattingProvider: &protocol.DocumentFormattingOptions{},
		},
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

	completions := hcl2lsp.Completions(cands)

	return &protocol.CompletionList{
		IsIncomplete: hcl2lsp.IsIncomplete(cands),
		Items:        completions,
	}, nil
}

func (s *Service) HandleTextDocumentDidOpen(ctx context.Context, params *protocol.DidOpenTextDocumentParams) (*[]protocol.Diagnostic, error) {
	fileName := hcl2lsp.FileNameItem(params.TextDocument)
	langID, err := languages.NewFromString(string(params.TextDocument.LanguageID))
	if err != nil {
		return nil, err
	}

	newFile := store.NewDocument(langID)
	newFile.SetVersion(params.TextDocument.Version)
	_, parseDiags := newFile.ParseHCL([]byte(params.TextDocument.Text), fileName)
	file := s.store.AddFile(fileName, newFile)

	diags, err := s.validateDocument(ctx, fileName, file, parseDiags)
	if err != nil {
		return nil, err
	}

	return &diags, nil
}

func (s *Service) HandleTextDocumentDidChange(ctx context.Context, params *protocol.DidChangeTextDocumentParams) (*[]protocol.Diagnostic, error) {
	fileName, file, parseDiags, err := s.applyTextDocumentChange(params)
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
func (s *Service) applyTextDocumentChange(params *protocol.DidChangeTextDocumentParams) (string, *store.Document, hcl.Diagnostics, error) {
	changesCount := len(params.ContentChanges)
	if changesCount == 0 {
		return "", nil, nil, nil
	}

	fileName := hcl2lsp.FileNameVersioned(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return "", nil, nil, err
	}

	file.SetVersion(params.TextDocument.Version)
	_, diags := file.UpdateHCL([]byte(params.ContentChanges[changesCount-1].Text), fileName)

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

	diags, err := s.validateDocument(ctx, fileName, file, parseDiags)
	if err != nil {
		return nil, err
	}

	return &diags, nil
}

// validateDocument runs the full validation pipeline for one document:
// reference validation, the missing-declaration check and schema validation.
func (s *Service) validateDocument(ctx context.Context, fileName string, file *store.Document, parseDiags hcl.Diagnostics) ([]protocol.Diagnostic, error) {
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

	diags := parseDiags

	pathContext, err := s.store.PathContext(langPath)
	if err != nil {
		return nil, err
	}

	originDiags := validation.UnreferencedOrigins(ctx, pathContext)
	for _, originDiag := range originDiags {
		diags = diags.Extend(originDiag)
	}

	schemaDiags, err := pathDec.ValidateFile(ctx, fileName)
	if err != nil {
		return nil, err
	}

	diags = diags.Extend(schemaDiags)

	s.logger.Debug("validated document",
		slog.String("file", fileName),
		slog.Int("diagnostics", len(diags)),
	)

	return hcl2lsp.Diagnostics(diags), nil
}

func (s *Service) HandleTextDocumentDidClose(ctx context.Context, params *protocol.DidCloseTextDocumentParams) error {
	s.store.RemoveFile(hcl2lsp.FileName(params.TextDocument))

	return nil
}

func (s *Service) HandleTextDocumentFormatting(ctx context.Context, params *protocol.DocumentFormattingParams) ([]protocol.TextEdit, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	hclFile := file.HCL()
	outBytes := hclwrite.Format(hclFile.Bytes)

	var edits []protocol.TextEdit

	if !bytes.Equal(hclFile.Bytes, outBytes) {
		startPos := protocol.Position{Line: 0, Character: 0}
		endPos := getLastPostionFromBytes(hclFile.Bytes)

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

func getLastPostionFromBytes(src []byte) protocol.Position {
	runes := []rune(string(src))

	var runeIndex uint
	var line uint
	var character uint

	for runeIndex < uint(len(runes)) {
		character += 1
		if runes[runeIndex] == '\n' {
			line += 1
			character = 0
		}
		runeIndex += 1
	}

	return protocol.Position{
		Line:      uint32(line),
		Character: uint32(character),
	}
}
