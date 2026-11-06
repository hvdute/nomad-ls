package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
)

// openDocsCommandID is the command a documentation code lens executes.
const openDocsCommandID = "nomad-ls.openDocumentation"

// HandleTextDocumentDocumentLink returns the documentation links of the file.
func (s *Service) HandleTextDocumentDocumentLink(ctx context.Context, params *protocol.DocumentLinkParams) ([]protocol.DocumentLink, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	dec := decoder.NewDecoder(&s.store)
	pathDec, err := dec.Path(lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	})
	if err != nil {
		return nil, err
	}

	links, err := pathDec.LinksInFile(fileName)
	if err != nil {
		return nil, err
	}

	src := file.Content()
	result := make([]protocol.DocumentLink, 0, len(links))
	for _, link := range links {
		result = append(result, protocol.DocumentLink{
			Range:   hcl2lsp.RangeFromHCL(link.Range, src),
			Target:  protocol.DocumentURI(link.URI),
			Tooltip: link.Tooltip,
		})
	}

	// LinksInFile only links dependency keys. Add a link on the block type
	// token for every block with a docs link, and link artifact sources.
	pathCtx, err := s.store.PathContext(lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	})
	if err != nil {
		return nil, err
	}
	if body, ok := file.HCL().Body.(*hclsyntax.Body); ok {
		result = append(result, docsBlockLinks(body, pathCtx.Schema, src)...)
		result = append(result, artifactSourceLinks(body, src)...)
	}

	return result, nil
}

// docsBlockLinks adds a documentation link on the type token of every block
// whose schema has a docs link.
func docsBlockLinks(body *hclsyntax.Body, bodySchema *schema.BodySchema, src []byte) []protocol.DocumentLink {
	if body == nil || bodySchema == nil {
		return nil
	}

	links := make([]protocol.DocumentLink, 0)
	for _, block := range body.Blocks {
		blockSchema, ok := bodySchema.Blocks[block.Type]
		if !ok {
			continue
		}

		if blockSchema.Body != nil && blockSchema.Body.DocsLink != nil && blockSchema.Body.DocsLink.URL != "" {
			links = append(links, protocol.DocumentLink{
				Range:   hcl2lsp.RangeFromHCL(block.TypeRange, src),
				Target:  protocol.DocumentURI(blockSchema.Body.DocsLink.URL),
				Tooltip: blockSchema.Body.DocsLink.Tooltip,
			})
		}

		links = append(links, docsBlockLinks(block.Body, blockSchema.Body, src)...)
	}

	return links
}

// artifactSourceLinks links literal HTTP(S) artifact sources to the URL they
// point at.
func artifactSourceLinks(body *hclsyntax.Body, src []byte) []protocol.DocumentLink {
	if body == nil {
		return nil
	}

	links := make([]protocol.DocumentLink, 0)
	for _, block := range body.Blocks {
		if block.Type == "artifact" && block.Body != nil {
			if attr, ok := block.Body.Attributes["source"]; ok {
				if url, ok := literalURL(attr.Expr); ok {
					links = append(links, protocol.DocumentLink{
						Range:   hcl2lsp.RangeFromHCL(attr.Expr.Range(), src),
						Target:  protocol.DocumentURI(url),
						Tooltip: "Artifact source",
					})
				}
			}
		}

		links = append(links, artifactSourceLinks(block.Body, src)...)
	}

	return links
}

// literalURL returns the value of a string literal that is an HTTP(S) URL.
func literalURL(expr hclsyntax.Expression) (string, bool) {
	value, diags := expr.Value(nil)
	if diags.HasErrors() || value.IsNull() || value.Type() != cty.String {
		return "", false
	}

	url := value.AsString()
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", false
	}

	return url, true
}

// HandleTextDocumentCodeLens returns a documentation lens for every block
// whose schema has a docs link.
func (s *Service) HandleTextDocumentCodeLens(ctx context.Context, params *protocol.CodeLensParams) ([]protocol.CodeLens, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	dec := decoder.NewDecoder(&s.store)
	dec.SetContext(decoder.DecoderContext{
		CodeLenses: []lang.CodeLensFunc{docsCodeLenses},
	})

	lenses, err := dec.CodeLensesForFile(ctx, lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	}, fileName)
	if err != nil {
		return nil, err
	}

	src := file.Content()
	result := make([]protocol.CodeLens, 0, len(lenses))
	for _, lens := range lenses {
		result = append(result, protocol.CodeLens{
			Range: hcl2lsp.RangeFromHCL(lens.Range, src),
			Command: &protocol.Command{
				Title:     lens.Command.Title,
				Command:   lens.Command.ID,
				Arguments: commandArguments(lens.Command.Arguments),
			},
		})
	}

	return result, nil
}

// HandleWorkspaceExecuteCommand runs the server commands. Documentation
// lenses ask the client to open the URL in an external program.
func (s *Service) HandleWorkspaceExecuteCommand(ctx context.Context, params *protocol.ExecuteCommandParams) (any, error) {
	switch params.Command {
	case openDocsCommandID:
		if len(params.Arguments) == 0 {
			return nil, fmt.Errorf("%s requires a URL argument", openDocsCommandID)
		}
		uri, ok := params.Arguments[0].(string)
		if !ok || uri == "" {
			return nil, fmt.Errorf("%s requires a URL string argument", openDocsCommandID)
		}
		if s.con == nil {
			return nil, nil
		}

		result := protocol.ShowDocumentResult{}
		if _, err := s.con.Call(ctx, protocol.MethodShowDocument, protocol.ShowDocumentParams{
			URI:      protocol.URI(uri),
			External: true,
		}, &result); err != nil {
			return nil, err
		}

		return result, nil
	}

	return nil, fmt.Errorf("unknown command: %s", params.Command)
}

// docsCodeLenses is a decoder code lens function which emits a documentation
// lens for every block with a docs link in the schema.
func docsCodeLenses(ctx context.Context, path lang.Path, file string) ([]lang.CodeLens, error) {
	pathReader, err := decoder.PathReaderFromContext(ctx)
	if err != nil {
		return nil, err
	}

	pathCtx, err := pathReader.PathContext(path)
	if err != nil {
		return nil, err
	}

	hclFile, ok := pathCtx.Files[file]
	if !ok {
		return nil, fmt.Errorf("file %q not found in path", file)
	}

	body, ok := hclFile.Body.(*hclsyntax.Body)
	if !ok {
		return nil, nil
	}

	lenses := make([]lang.CodeLens, 0)
	appendDocsLenses(body, pathCtx.Schema, &lenses)

	return lenses, nil
}

func appendDocsLenses(body *hclsyntax.Body, bodySchema *schema.BodySchema, lenses *[]lang.CodeLens) {
	if body == nil || bodySchema == nil {
		return
	}

	for _, block := range body.Blocks {
		blockSchema, ok := bodySchema.Blocks[block.Type]
		if !ok {
			continue
		}

		if blockSchema.Body != nil && blockSchema.Body.DocsLink != nil && blockSchema.Body.DocsLink.URL != "" {
			*lenses = append(*lenses, lang.CodeLens{
				Range: block.TypeRange,
				Command: lang.Command{
					Title: "View documentation",
					ID:    openDocsCommandID,
					Arguments: []lang.CommandArgument{
						docsArgument{URL: blockSchema.Body.DocsLink.URL},
					},
				},
			})
		}

		appendDocsLenses(block.Body, blockSchema.Body, lenses)
	}
}

// docsArgument is a command argument which marshals to the URL string.
type docsArgument struct {
	URL string
}

func (a docsArgument) MarshalJSON() ([]byte, error) {
	return json.Marshal(a.URL)
}

func commandArguments(arguments []lang.CommandArgument) []interface{} {
	result := make([]interface{}, 0, len(arguments))
	for _, argument := range arguments {
		raw, err := argument.MarshalJSON()
		if err != nil {
			continue
		}

		var value interface{}
		if err := json.Unmarshal(raw, &value); err != nil {
			continue
		}
		result = append(result, value)
	}

	return result
}
