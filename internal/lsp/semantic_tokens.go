package lsp

import (
	"bytes"
	"context"
	"sort"
	"unicode/utf8"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
)

// methodSemanticTokensFull is the request name for full semantic tokens. The
// protocol package does not define it.
const methodSemanticTokensFull = "textDocument/semanticTokens/full"

// semanticTokenTypes is the ordered legend sent to the client. The LSP
// encodes the position in this list, so the order must not change without a
// matching change to hclSemanticTokenType.
var semanticTokenTypes = []protocol.SemanticTokenTypes{
	protocol.SemanticTokenKeyword,
	protocol.SemanticTokenString,
	protocol.SemanticTokenNumber,
	protocol.SemanticTokenProperty,
	protocol.SemanticTokenVariable,
	protocol.SemanticTokenFunction,
	protocol.SemanticTokenType,
	protocol.SemanticTokenComment,
}

var semanticTokenModifiers = []protocol.SemanticTokenModifiers{
	protocol.SemanticTokenModifierModification,
}

// hclSemanticTokenType maps an hcl-lang token type onto the LSP legend type.
var hclSemanticTokenType = map[lang.SemanticTokenType]protocol.SemanticTokenTypes{
	lang.TokenAttrName:      protocol.SemanticTokenProperty,
	lang.TokenBlockType:     protocol.SemanticTokenKeyword,
	lang.TokenBlockLabel:    protocol.SemanticTokenString,
	lang.TokenBool:          protocol.SemanticTokenKeyword,
	lang.TokenString:        protocol.SemanticTokenString,
	lang.TokenNumber:        protocol.SemanticTokenNumber,
	lang.TokenObjectKey:     protocol.SemanticTokenProperty,
	lang.TokenMapKey:        protocol.SemanticTokenProperty,
	lang.TokenKeyword:       protocol.SemanticTokenKeyword,
	lang.TokenReferenceStep: protocol.SemanticTokenVariable,
	lang.TokenTypeComplex:   protocol.SemanticTokenType,
	lang.TokenTypePrimitive: protocol.SemanticTokenType,
	lang.TokenFunctionName:  protocol.SemanticTokenFunction,
}

// semanticTokensOptions is the capability advertised for semantic tokens.
type semanticTokensOptions struct {
	Legend protocol.SemanticTokensLegend `json:"legend"`
	Full   bool                          `json:"full"`
	Range  bool                          `json:"range,omitempty"`
}

// semanticToken is a token with protocol positions, ready for delta encoding.
type semanticToken struct {
	start protocol.Position
	end   protocol.Position
	kind  protocol.SemanticTokenTypes
	mods  []protocol.SemanticTokenModifiers
}

func (s *Service) HandleTextDocumentSemanticTokensFull(ctx context.Context, params *protocol.SemanticTokensParams) (*protocol.SemanticTokens, error) {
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

	decoded, err := pathDec.SemanticTokensInFile(ctx, fileName)
	if err != nil {
		return nil, err
	}

	src := file.Content()
	tokens := make([]semanticToken, 0, len(decoded))
	for _, token := range decoded {
		kind, ok := hclSemanticTokenType[token.Type]
		if !ok {
			continue
		}

		mods := make([]protocol.SemanticTokenModifiers, 0, len(token.Modifiers))
		for _, modifier := range token.Modifiers {
			if modifier == lang.TokenModifierDependent {
				mods = append(mods, protocol.SemanticTokenModifierModification)
			}
		}

		tokens = append(tokens, semanticToken{
			start: hcl2lsp.PositionFromHCL(token.Range.Start, src),
			end:   hcl2lsp.PositionFromHCL(token.Range.End, src),
			kind:  kind,
			mods:  mods,
		})
	}

	tokens = append(tokens, commentSemanticTokens(src, fileName)...)

	return &protocol.SemanticTokens{
		Data: encodeSemanticTokens(tokens),
	}, nil
}

// commentSemanticTokens splits comment tokens into one token per line so that
// clients can render comments even though the decoder does not produce them.
func commentSemanticTokens(src []byte, fileName string) []semanticToken {
	tokens, diags := hclsyntax.LexConfig(src, fileName, hcl.InitialPos)
	if diags.HasErrors() {
		return nil
	}

	result := make([]semanticToken, 0)

	for _, token := range tokens {
		if token.Type != hclsyntax.TokenComment {
			continue
		}

		offset := token.Range.Start.Byte
		for offset < token.Range.End.Byte {
			lineEnd := len(src)
			if idx := bytes.IndexByte(src[offset:], '\n'); idx >= 0 {
				lineEnd = offset + idx
			}

			segmentEnd := lineEnd
			for segmentEnd > offset && (src[segmentEnd-1] == '\r' || src[segmentEnd-1] == ' ') {
				segmentEnd--
			}

			if segmentEnd > offset {
				result = append(result, semanticToken{
					start: positionAtByte(src, offset),
					end:   positionAtByte(src, segmentEnd),
					kind:  protocol.SemanticTokenComment,
				})
			}

			if lineEnd >= token.Range.End.Byte || lineEnd >= len(src) {
				break
			}
			offset = lineEnd + 1
		}
	}

	return result
}

// encodeSemanticTokens turns tokens into the LSP relative delta encoding.
func encodeSemanticTokens(tokens []semanticToken) []uint32 {
	sort.SliceStable(tokens, func(i, j int) bool {
		if tokens[i].start.Line != tokens[j].start.Line {
			return tokens[i].start.Line < tokens[j].start.Line
		}

		return tokens[i].start.Character < tokens[j].start.Character
	})

	data := make([]uint32, 0, len(tokens)*5)

	var previousLine uint32
	var previousCharacter uint32
	lastLine := uint32(0)
	lastEnd := uint32(0)

	for _, token := range tokens {
		// Tokens must not overlap. A comment can start where the previous
		// line ended; anything earlier is dropped.
		if token.start.Line == lastLine && token.start.Character < lastEnd {
			continue
		}
		if token.end.Line != token.start.Line {
			continue
		}

		length := token.end.Character - token.start.Character
		if length == 0 {
			continue
		}

		deltaLine := token.start.Line - previousLine
		deltaStart := token.start.Character
		if deltaLine == 0 {
			deltaStart = token.start.Character - previousCharacter
		}

		data = append(data,
			deltaLine,
			deltaStart,
			length,
			uint32(tokenTypeIndex(token.kind)),
			modifierBits(token.mods),
		)

		previousLine = token.start.Line
		previousCharacter = token.start.Character
		lastLine = token.start.Line
		lastEnd = token.end.Character
	}

	return data
}

func tokenTypeIndex(kind protocol.SemanticTokenTypes) int {
	for i, candidate := range semanticTokenTypes {
		if candidate == kind {
			return i
		}
	}

	return 0
}

func modifierBits(modifiers []protocol.SemanticTokenModifiers) uint32 {
	var bits uint32
	for _, modifier := range modifiers {
		for i, candidate := range semanticTokenModifiers {
			if candidate == modifier {
				bits |= 1 << uint(i)
			}
		}
	}

	return bits
}

// positionAtByte converts a byte offset into an LSP position.
func positionAtByte(src []byte, offset int) protocol.Position {
	if offset > len(src) {
		offset = len(src)
	}
	if offset < 0 {
		offset = 0
	}

	line := uint32(0)
	lineStart := 0
	for {
		idx := bytes.IndexByte(src[lineStart:offset], '\n')
		if idx < 0 {
			break
		}
		line++
		lineStart += idx + 1
	}

	return protocol.Position{
		Line:      line,
		Character: utf16Length(src[lineStart:offset]),
	}
}

// utf16Length returns the number of UTF-16 code units needed to encode b.
func utf16Length(b []byte) uint32 {
	units := uint32(0)
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		b = b[size:]
		if r >= 0x10000 {
			units += 2
		} else {
			units++
		}
	}

	return units
}
