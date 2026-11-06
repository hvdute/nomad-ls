package lsp

import (
	"encoding/json"

	"go.lsp.dev/protocol"
)

// positionEncodingUTF16 is the only position encoding this server implements.
// It is also the LSP default and the one encoding every client must support.
const positionEncodingUTF16 = "utf-16"

// ServerCapabilities is the server capability set. It embeds the protocol
// capabilities and adds the LSP 3.17 fields that the protocol package does not
// model yet.
type ServerCapabilities struct {
	protocol.ServerCapabilities

	PositionEncoding string `json:"positionEncoding,omitempty"`

	DiagnosticProvider *diagnosticOptions `json:"diagnosticProvider,omitempty"`

	InlayHintProvider *inlayHintOptions `json:"inlayHintProvider,omitempty"`
}

// settings is the server configuration provided in initializationOptions.
type settings struct {
	Diagnostics struct {
		Mode string `json:"mode,omitempty"`
	} `json:"diagnostics,omitempty"`
	InlayHints struct {
		Enabled *bool `json:"enabled,omitempty"`
	} `json:"inlayHints,omitempty"`
	VariableFiles []string `json:"variableFiles,omitempty"`
}

type rawInitializeOptions struct {
	Diagnostics *struct {
		Mode string `json:"mode,omitempty"`
	} `json:"diagnostics,omitempty"`
	VariableFiles []string `json:"variableFiles,omitempty"`
	NomadLS       *struct {
		Diagnostics *struct {
			Mode string `json:"mode,omitempty"`
		} `json:"diagnostics,omitempty"`
		InlayHints *struct {
			Enabled *bool `json:"enabled,omitempty"`
		} `json:"inlayHints,omitempty"`
		VariableFiles []string `json:"variableFiles,omitempty"`
	} `json:"nomad-ls,omitempty"`
	InlayHints *struct {
		Enabled *bool `json:"enabled,omitempty"`
	} `json:"inlayHints,omitempty"`
}

// parseSettings reads initializationOptions. Unknown or invalid values keep
// the default, which selects pull diagnostics when the client supports them.
func parseSettings(raw json.RawMessage) settings {
	result := settings{}
	if len(raw) == 0 {
		return result
	}

	options := rawInitializeOptions{}
	if err := json.Unmarshal(raw, &options); err != nil {
		return result
	}

	mode := ""
	if options.Diagnostics != nil {
		mode = options.Diagnostics.Mode
	} else if options.NomadLS != nil && options.NomadLS.Diagnostics != nil {
		mode = options.NomadLS.Diagnostics.Mode
	}

	switch mode {
	case diagnosticsModePush, diagnosticsModePull:
		result.Diagnostics.Mode = mode
	}

	if options.InlayHints != nil {
		result.InlayHints.Enabled = options.InlayHints.Enabled
	} else if options.NomadLS != nil && options.NomadLS.InlayHints != nil {
		result.InlayHints.Enabled = options.NomadLS.InlayHints.Enabled
	}

	if len(options.VariableFiles) > 0 {
		result.VariableFiles = options.VariableFiles
	} else if options.NomadLS != nil {
		result.VariableFiles = options.NomadLS.VariableFiles
	}

	return result
}

// InitializeResult is the response to the initialize request.
type InitializeResult struct {
	Capabilities ServerCapabilities   `json:"capabilities"`
	ServerInfo   *protocol.ServerInfo `json:"serverInfo,omitempty"`
}

// clientCapabilities is the subset of client capabilities that gate optional
// server features.
type clientCapabilities struct {
	snippetSupport      bool
	completionResolve   bool
	hierarchicalSymbols bool
	semanticTokens      bool
	documentLinks       bool
	codeLens            bool
	renamePrepare       bool
	codeActionLiterals  bool
	pullDiagnostics     bool
	inlayHints          bool
	workspaceFolders    bool
	configuration       bool
	watchedFiles        bool
	positionEncodings   []string
}

// rawInitializeParams mirrors the parts of the initialize request that the
// protocol types do not model, or that the server tracks as feature gates.
type rawInitializeParams struct {
	Capabilities          rawClientCapabilities      `json:"capabilities"`
	InitializationOptions json.RawMessage            `json:"initializationOptions,omitempty"`
	RootURI               *protocol.DocumentURI      `json:"rootUri,omitempty"`
	RootPath              string                     `json:"rootPath,omitempty"`
	WorkspaceFolders      []protocol.WorkspaceFolder `json:"workspaceFolders,omitempty"`
	VariableFiles         []string                   `json:"variableFiles,omitempty"`
}

type rawClientCapabilities struct {
	General      *rawGeneralCapabilities      `json:"general,omitempty"`
	TextDocument *rawTextDocumentCapabilities `json:"textDocument,omitempty"`
	Workspace    *rawWorkspaceCapabilities    `json:"workspace,omitempty"`
}

type rawGeneralCapabilities struct {
	PositionEncodings []string `json:"positionEncodings,omitempty"`
}

type rawTextDocumentCapabilities struct {
	Completion     *rawCompletionCapabilities     `json:"completion,omitempty"`
	DocumentSymbol *rawDocumentSymbolCapabilities `json:"documentSymbol,omitempty"`
	SemanticTokens *struct{}                      `json:"semanticTokens,omitempty"`
	DocumentLink   *struct{}                      `json:"documentLink,omitempty"`
	CodeLens       *struct{}                      `json:"codeLens,omitempty"`
	Rename         *rawRenameCapabilities         `json:"rename,omitempty"`
	CodeAction     *rawCodeActionCapabilities     `json:"codeAction,omitempty"`
	Diagnostic     *struct{}                      `json:"diagnostic,omitempty"`
	InlayHint      *struct{}                      `json:"inlayHint,omitempty"`
}

type rawCompletionCapabilities struct {
	CompletionItem *rawCompletionItemCapabilities `json:"completionItem,omitempty"`
}

type rawCompletionItemCapabilities struct {
	SnippetSupport bool `json:"snippetSupport,omitempty"`
	ResolveSupport *struct {
		Properties []string `json:"properties,omitempty"`
	} `json:"resolveSupport,omitempty"`
}

type rawDocumentSymbolCapabilities struct {
	HierarchicalDocumentSymbolSupport bool `json:"hierarchicalDocumentSymbolSupport,omitempty"`
}

type rawRenameCapabilities struct {
	PrepareSupport bool `json:"prepareSupport,omitempty"`
}

type rawCodeActionCapabilities struct {
	CodeActionLiteralSupport *struct{} `json:"codeActionLiteralSupport,omitempty"`
}

type rawWorkspaceCapabilities struct {
	WorkspaceFolders      bool      `json:"workspaceFolders,omitempty"`
	Configuration         bool      `json:"configuration,omitempty"`
	DidChangeWatchedFiles *struct{} `json:"didChangeWatchedFiles,omitempty"`
}

func parseClientCapabilities(params *rawInitializeParams) clientCapabilities {
	caps := clientCapabilities{}

	if params.Capabilities.General != nil {
		caps.positionEncodings = params.Capabilities.General.PositionEncodings
	}

	textDocument := params.Capabilities.TextDocument
	if textDocument != nil {
		if textDocument.Completion != nil && textDocument.Completion.CompletionItem != nil {
			caps.snippetSupport = textDocument.Completion.CompletionItem.SnippetSupport
			caps.completionResolve = textDocument.Completion.CompletionItem.ResolveSupport != nil
		}
		if textDocument.DocumentSymbol != nil {
			caps.hierarchicalSymbols = textDocument.DocumentSymbol.HierarchicalDocumentSymbolSupport
		}
		caps.semanticTokens = textDocument.SemanticTokens != nil
		caps.documentLinks = textDocument.DocumentLink != nil
		caps.codeLens = textDocument.CodeLens != nil
		if textDocument.Rename != nil {
			caps.renamePrepare = textDocument.Rename.PrepareSupport
		}
		if textDocument.CodeAction != nil {
			caps.codeActionLiterals = textDocument.CodeAction.CodeActionLiteralSupport != nil
		}
		caps.pullDiagnostics = textDocument.Diagnostic != nil
		caps.inlayHints = textDocument.InlayHint != nil
	}

	if params.Capabilities.Workspace != nil {
		caps.workspaceFolders = params.Capabilities.Workspace.WorkspaceFolders
		caps.configuration = params.Capabilities.Workspace.Configuration
		caps.watchedFiles = params.Capabilities.Workspace.DidChangeWatchedFiles != nil
	}

	return caps
}

// supportsPositionEncoding reports whether the client listed the given
// encoding. Clients that send no preference are assumed to support UTF-16.
func (c clientCapabilities) supportsPositionEncoding(encoding string) bool {
	if len(c.positionEncodings) == 0 {
		return encoding == positionEncodingUTF16
	}
	for _, candidate := range c.positionEncodings {
		if candidate == encoding {
			return true
		}
	}

	return false
}

// serverCapabilities returns the capabilities advertised for the current
// client.
func (s *Service) serverCapabilities() ServerCapabilities {
	s.mu.RLock()
	client := s.client
	currentSettings := s.settings
	s.mu.RUnlock()

	pullActive := client.pullDiagnostics && currentSettings.Diagnostics.Mode != diagnosticsModePush

	inlayHintsActive := client.inlayHints
	if inlayHintsActive && currentSettings.InlayHints.Enabled != nil {
		inlayHintsActive = *currentSettings.InlayHints.Enabled
	}

	capabilities := protocol.ServerCapabilities{
		TextDocumentSync: &protocol.TextDocumentSyncOptions{
			Change:    protocol.TextDocumentSyncKindIncremental,
			OpenClose: true,
			Save:      &protocol.SaveOptions{},
		},
		CompletionProvider: &protocol.CompletionOptions{
			ResolveProvider:   true,
			TriggerCharacters: []string{"=", ".", "\"", "{", "(", ","},
		},
		HoverProvider: &protocol.HoverOptions{},
		SignatureHelpProvider: &protocol.SignatureHelpOptions{
			TriggerCharacters:   []string{"(", ","},
			RetriggerCharacters: []string{")"},
		},
		DefinitionProvider:              true,
		RenameProvider:                  &protocol.RenameOptions{PrepareProvider: true},
		ReferencesProvider:              true,
		DocumentSymbolProvider:          true,
		FoldingRangeProvider:            true,
		DocumentFormattingProvider:      &protocol.DocumentFormattingOptions{},
		DocumentRangeFormattingProvider: &protocol.DocumentRangeFormattingOptions{},
		SelectionRangeProvider:          true,
		Workspace: &protocol.ServerCapabilitiesWorkspace{
			WorkspaceFolders: &protocol.ServerCapabilitiesWorkspaceFolders{
				Supported:           true,
				ChangeNotifications: true,
			},
		},
		DocumentOnTypeFormattingProvider: &protocol.DocumentOnTypeFormattingOptions{
			FirstTriggerCharacter: "}",
			MoreTriggerCharacter:  []string{"\n"},
		},
	}

	if client.codeActionLiterals {
		capabilities.CodeActionProvider = &protocol.CodeActionOptions{
			CodeActionKinds: []protocol.CodeActionKind{
				protocol.QuickFix,
				protocol.Source,
			},
		}
	}

	if client.documentLinks {
		capabilities.DocumentLinkProvider = &protocol.DocumentLinkOptions{}
	}
	if client.codeLens {
		capabilities.CodeLensProvider = &protocol.CodeLensOptions{}
		capabilities.ExecuteCommandProvider = &protocol.ExecuteCommandOptions{
			Commands: []string{openDocsCommandID},
		}
	}

	if client.semanticTokens {
		capabilities.SemanticTokensProvider = semanticTokensOptions{
			Legend: protocol.SemanticTokensLegend{
				TokenTypes:     semanticTokenTypes,
				TokenModifiers: semanticTokenModifiers,
			},
			Full: true,
		}
	}

	if !client.supportsPositionEncoding(positionEncodingUTF16) {
		s.logger.Warn("client does not advertise utf-16 position encoding; using utf-16 anyway")
	}

	result := ServerCapabilities{
		ServerCapabilities: capabilities,
		PositionEncoding:   positionEncodingUTF16,
	}

	if pullActive {
		result.DiagnosticProvider = &diagnosticOptions{
			InterFileDependencies: false,
			WorkspaceDiagnostics:  false,
		}
	}

	if inlayHintsActive {
		result.InlayHintProvider = &inlayHintOptions{}
	}

	return result
}
