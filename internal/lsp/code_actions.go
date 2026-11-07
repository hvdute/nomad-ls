package lsp

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
	"github.com/loczek/nomad-ls/internal/languages"
)

var undeclaredAddress = regexp.MustCompile(`No declaration found for "([^"]+)"`)
var backtickedToken = regexp.MustCompile("`([^`]+)`")

// codeActionIndex maps AST nodes to their parent body and schema.
type codeActionIndex struct {
	bodies  map[*hclsyntax.Body]*schema.BodySchema
	attrs   map[*hclsyntax.Attribute]*hclsyntax.Body
	blocks  map[*hclsyntax.Block]*hclsyntax.Body
	parents map[*hclsyntax.Body]*hclsyntax.Body
}

func newCodeActionIndex(body *hclsyntax.Body, bodySchema *schema.BodySchema) *codeActionIndex {
	index := &codeActionIndex{
		bodies:  make(map[*hclsyntax.Body]*schema.BodySchema),
		attrs:   make(map[*hclsyntax.Attribute]*hclsyntax.Body),
		blocks:  make(map[*hclsyntax.Block]*hclsyntax.Body),
		parents: make(map[*hclsyntax.Body]*hclsyntax.Body),
	}
	if body != nil {
		index.add(body, nil, bodySchema)
	}

	return index
}

func (idx *codeActionIndex) add(body, parent *hclsyntax.Body, bodySchema *schema.BodySchema) {
	if body == nil {
		return
	}

	idx.bodies[body] = bodySchema
	if parent != nil {
		idx.parents[body] = parent
	}

	for _, attr := range body.Attributes {
		idx.attrs[attr] = body
	}

	for _, block := range body.Blocks {
		idx.blocks[block] = body

		var childSchema *schema.BodySchema
		if bodySchema != nil {
			if blockSchema, ok := bodySchema.Blocks[block.Type]; ok {
				childSchema = blockSchema.Body
			}
		}

		idx.add(block.Body, body, childSchema)
	}
}

func (idx *codeActionIndex) attributeAt(offset int) (*hclsyntax.Attribute, *hclsyntax.Body) {
	var found *hclsyntax.Attribute
	for attr := range idx.attrs {
		if !attr.SrcRange.ContainsOffset(offset) && !attr.NameRange.ContainsOffset(offset) {
			continue
		}
		if found == nil || attr.SrcRange.End.Byte-attr.SrcRange.Start.Byte < found.SrcRange.End.Byte-found.SrcRange.Start.Byte {
			found = attr
		}
	}
	if found == nil {
		return nil, nil
	}

	return found, idx.attrs[found]
}

func (idx *codeActionIndex) blockAt(offset int) (*hclsyntax.Block, *hclsyntax.Body) {
	var found *hclsyntax.Block
	for block := range idx.blocks {
		rng := hcl.Range{Start: block.TypeRange.Start, End: block.CloseBraceRange.End}
		if !rng.ContainsOffset(offset) && !block.TypeRange.ContainsOffset(offset) {
			continue
		}
		if found == nil || rng.End.Byte-rng.Start.Byte < found.CloseBraceRange.End.Byte-found.TypeRange.Start.Byte {
			found = block
		}
	}
	if found == nil {
		return nil, nil
	}

	return found, idx.blocks[found]
}

func (idx *codeActionIndex) bodyAt(offset int) *hclsyntax.Body {
	var found *hclsyntax.Body
	for body := range idx.bodies {
		if !body.SrcRange.ContainsOffset(offset) {
			continue
		}
		if found == nil || body.SrcRange.End.Byte-body.SrcRange.Start.Byte < found.SrcRange.End.Byte-found.SrcRange.Start.Byte {
			found = body
		}
	}

	return found
}

// HandleTextDocumentCodeAction returns quick fixes for the diagnostics in the
// requested range and a format document action.
func (s *Service) HandleTextDocumentCodeAction(ctx context.Context, params *protocol.CodeActionParams) ([]protocol.CodeAction, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	src := file.Content()
	body, ok := file.HCL().Body.(*hclsyntax.Body)
	if !ok {
		return nil, nil
	}

	bodySchema, err := languages.ToSchema(file.LanguageID(), file.Content())
	if err != nil {
		return nil, err
	}
	index := newCodeActionIndex(body, &bodySchema)
	documentURI := locationURI(fileName)

	actions := make([]protocol.CodeAction, 0)
	seen := make(map[string]struct{})

	add := func(action protocol.CodeAction) {
		key := string(action.Kind) + "|" + action.Title
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		actions = append(actions, action)
	}

	for _, diagnostic := range params.Context.Diagnostics {
		code, ok := diagnostic.Code.(string)
		if !ok {
			continue
		}

		start := hcl2lsp.ByteOffset(diagnostic.Range.Start, src)

		switch code {
		case "schema/unexpected-attribute":
			attr, parent := index.attributeAt(start)
			if attr == nil {
				continue
			}

			add(removeAction(documentURI, src, attr.SrcRange, "Remove unexpected attribute"))
			for _, suggestion := range attributeSuggestions(parent, index, attr.Name) {
				add(replaceAction(documentURI, src, attr.NameRange, suggestion,
					fmt.Sprintf("Change to %q", suggestion)))
			}
		case "schema/unexpected-block":
			block, _ := index.blockAt(start)
			if block == nil {
				continue
			}

			add(removeAction(documentURI, src, blockRange(block), "Remove unexpected block"))
			for _, suggestion := range blockSuggestions(index, block, block.Type) {
				add(replaceAction(documentURI, src, block.TypeRange, suggestion,
					fmt.Sprintf("Change to %q", suggestion)))
			}
		case "schema/missing-required":
			missingBody := index.bodyAt(start)
			if missingBody == nil {
				continue
			}
			missingSchema := index.bodies[missingBody]
			if missingSchema == nil {
				continue
			}

			for _, name := range missingRequiredAttributes(missingBody, missingSchema) {
				edit := addAttributeEdit(src, missingBody, name, placeholder(missingSchema.Attributes[name]))
				add(protocol.CodeAction{
					Title: fmt.Sprintf("Add required attribute %q", name),
					Kind:  protocol.QuickFix,
					Edit:  workspaceEdit(documentURI, []protocol.TextEdit{edit}),
				})
			}
		case "schema/deprecated":
			attr, parent := index.attributeAt(start)
			if attr == nil {
				continue
			}
			parentSchema := index.bodies[parent]
			if parentSchema == nil {
				continue
			}
			attrSchema := parentSchema.Attributes[attr.Name]
			if attrSchema == nil {
				continue
			}

			if replacement := deprecatedReplacement(attrSchema, parentSchema); replacement != "" {
				add(replaceAction(documentURI, src, attr.NameRange, replacement,
					fmt.Sprintf("Replace %q with %q", attr.Name, replacement)))
			}
		case "references/undeclared":
			match := undeclaredAddress.FindStringSubmatch(diagnostic.Message)
			if len(match) != 2 {
				continue
			}

			kind, name := splitAddress(match[1])
			if name == "" {
				continue
			}
			edit := declareEdit(src, body, kind, name)
			add(protocol.CodeAction{
				Title: fmt.Sprintf("Declare %s %q", kind, name),
				Kind:  protocol.QuickFix,
				Edit:  workspaceEdit(documentURI, []protocol.TextEdit{edit}),
			})
		}
	}

	if actionKindAllowed(params.Context.Only, protocol.Source) {
		edits, err := s.HandleTextDocumentFormatting(ctx, &protocol.DocumentFormattingParams{
			TextDocument: params.TextDocument,
			Options:      protocol.FormattingOptions{},
		})
		if err == nil && len(edits) > 0 {
			add(protocol.CodeAction{
				Title: "Format document",
				Kind:  protocol.Source,
				Edit:  workspaceEdit(documentURI, edits),
			})
		}
	}

	filtered := make([]protocol.CodeAction, 0, len(actions))
	for _, action := range actions {
		if actionKindAllowed(params.Context.Only, action.Kind) {
			filtered = append(filtered, action)
		}
	}

	return filtered, nil
}

// actionKindAllowed reports whether the requested code action kinds include
// kind. An empty request accepts everything.
func actionKindAllowed(only []protocol.CodeActionKind, kind protocol.CodeActionKind) bool {
	if len(only) == 0 {
		return true
	}

	for _, requested := range only {
		if kind == requested || strings.HasPrefix(string(kind), string(requested)+".") {
			return true
		}
	}

	return false
}

func removeAction(documentURI protocol.DocumentURI, src []byte, rng hcl.Range, title string) protocol.CodeAction {
	start := lineStartOf(src, rng.Start.Byte)
	end := lineEndWithNewline(src, rng.End.Byte)

	return protocol.CodeAction{
		Title: title,
		Kind:  protocol.QuickFix,
		Edit: workspaceEdit(documentURI, []protocol.TextEdit{{
			Range:   rangeAtOffsets(src, start, end),
			NewText: "",
		}}),
	}
}

func replaceAction(documentURI protocol.DocumentURI, src []byte, rng hcl.Range, newText, title string) protocol.CodeAction {
	return protocol.CodeAction{
		Title: title,
		Kind:  protocol.QuickFix,
		Edit: workspaceEdit(documentURI, []protocol.TextEdit{{
			Range:   hcl2lsp.RangeFromHCL(rng, src),
			NewText: newText,
		}}),
	}
}

func workspaceEdit(documentURI protocol.DocumentURI, edits []protocol.TextEdit) *protocol.WorkspaceEdit {
	return &protocol.WorkspaceEdit{
		Changes: map[protocol.DocumentURI][]protocol.TextEdit{
			documentURI: edits,
		},
	}
}

// addAttributeEdit inserts an attribute right after the opening brace of the
// body.
func addAttributeEdit(src []byte, body *hclsyntax.Body, name, value string) protocol.TextEdit {
	insertAt := body.SrcRange.Start.Byte + 1

	indent := bodyIndent(src, body)
	text := "\n" + indent + name + " = " + value

	return protocol.TextEdit{
		Range:   rangeAtOffsets(src, insertAt, insertAt),
		NewText: text,
	}
}

// bodyIndent returns the indentation of the attributes in the body.
func bodyIndent(src []byte, body *hclsyntax.Body) string {
	lineStart := lineStartOf(src, body.SrcRange.Start.Byte)
	indent := ""
	for lineStart < len(src) && (src[lineStart] == ' ' || src[lineStart] == '\t') {
		indent += string(src[lineStart])
		lineStart++
	}

	return indent + "  "
}

func missingRequiredAttributes(body *hclsyntax.Body, bodySchema *schema.BodySchema) []string {
	if bodySchema == nil {
		return nil
	}

	names := make([]string, 0)
	for name, attrSchema := range bodySchema.Attributes {
		if !attrSchema.IsRequired {
			continue
		}
		if _, ok := body.Attributes[name]; ok {
			continue
		}
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// attributeSuggestions returns the attribute and block names of the parent
// body which are close to the unknown name.
func attributeSuggestions(parent *hclsyntax.Body, index *codeActionIndex, name string) []string {
	if parent == nil {
		return nil
	}

	return suggestions(index.bodies[parent], name)
}

func blockSuggestions(index *codeActionIndex, block *hclsyntax.Block, name string) []string {
	parent := index.blocks[block]
	if parent == nil {
		return nil
	}

	return suggestions(index.bodies[parent], name)
}

func suggestions(bodySchema *schema.BodySchema, name string) []string {
	if bodySchema == nil {
		return nil
	}

	candidates := make([]string, 0, len(bodySchema.Attributes)+len(bodySchema.Blocks))
	for candidate := range bodySchema.Attributes {
		candidates = append(candidates, candidate)
	}
	for candidate := range bodySchema.Blocks {
		candidates = append(candidates, candidate)
	}

	type match struct {
		name     string
		distance int
	}

	matches := make([]match, 0)
	for _, candidate := range candidates {
		distance := levenshtein(strings.ToLower(name), strings.ToLower(candidate))
		if distance == 0 || distance > 2 {
			continue
		}
		matches = append(matches, match{name: candidate, distance: distance})
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].distance != matches[j].distance {
			return matches[i].distance < matches[j].distance
		}

		return matches[i].name < matches[j].name
	})

	result := make([]string, 0, len(matches))
	for _, candidate := range matches {
		result = append(result, candidate.name)
	}

	return result
}

// deprecatedReplacement extracts a same-body replacement attribute from the
// deprecation description. Fields whose replacement has different semantics
// are skipped.
func deprecatedReplacement(attrSchema *schema.AttributeSchema, bodySchema *schema.BodySchema) string {
	if bodySchema == nil || attrSchema == nil {
		return ""
	}
	description := attrSchema.Description
	if strings.Contains(strings.ToLower(description.Value), "opposite") {
		return ""
	}

	oldShape := constraintShape(attrSchema.Constraint)
	if oldShape == "" {
		return ""
	}

	for _, match := range backtickedToken.FindAllStringSubmatch(description.Value, -1) {
		candidate := strings.TrimSpace(match[1])
		if !hclIdentifier.MatchString(candidate) {
			continue
		}

		candidateSchema, ok := bodySchema.Attributes[candidate]
		if !ok {
			continue
		}
		if constraintShape(candidateSchema.Constraint) != oldShape {
			continue
		}

		return candidate
	}

	return ""
}

// constraintShape describes the value shape of a constraint so that a
// deprecated field is only replaced by a field of the same shape.
func constraintShape(cons schema.Constraint) string {
	switch c := cons.(type) {
	case schema.LiteralValue:
		return c.Value.Type().FriendlyName()
	case schema.LiteralType:
		return c.Type.FriendlyName()
	case schema.OneOf:
		for _, inner := range c {
			if shape := constraintShape(inner); shape != "" {
				return shape
			}
		}
	case schema.AnyExpression:
		return c.OfType.FriendlyName()
	case schema.Reference:
		return c.OfType.FriendlyName()
	}

	return ""
}

// declareEdit inserts a declaration for an undeclared var or local.
func declareEdit(src []byte, body *hclsyntax.Body, kind, name string) protocol.TextEdit {
	blockType := "variables"
	if kind == "local" {
		blockType = "locals"
	}

	blockLine := blockType + " {\n  " + name + " = \"\"\n}\n"

	// Reuse an existing block of the same kind when there is one.
	for _, block := range body.Blocks {
		if block.Type != blockType {
			continue
		}

		insertAt := block.OpenBraceRange.End.Byte
		indent := bodyIndent(src, block.Body)
		text := "\n" + indent + name + " = \"\""

		return protocol.TextEdit{
			Range:   rangeAtOffsets(src, insertAt, insertAt),
			NewText: text,
		}
	}

	text := "\n" + blockLine
	if len(src) == 0 || src[len(src)-1] != '\n' {
		text = "\n" + text
	}

	return protocol.TextEdit{
		Range:   rangeAtOffsets(src, len(src), len(src)),
		NewText: text,
	}
}

func splitAddress(address string) (string, string) {
	parts := strings.Split(address, ".")
	if len(parts) < 2 {
		return parts[0], ""
	}

	return parts[0], parts[len(parts)-1]
}

// placeholder renders a value for a schema attribute. The constraint wins
// over the default because a default may be empty even when the field only
// accepts one of a set of literal values.
func placeholder(attrSchema *schema.AttributeSchema) string {
	if attrSchema == nil {
		return "null"
	}

	if value, ok := constraintPlaceholder(attrSchema.Constraint); ok {
		return value
	}

	if defaultValue, ok := attrSchema.DefaultValue.(schema.DefaultValue); ok && defaultValue.Value != cty.NilVal {
		return ctyValueText(defaultValue.Value)
	}

	return "null"
}

func constraintPlaceholder(cons schema.Constraint) (string, bool) {
	switch c := cons.(type) {
	case schema.LiteralValue:
		return ctyValueText(c.Value), true
	case schema.LiteralType:
		return typePlaceholder(c.Type)
	case schema.OneOf:
		for _, inner := range c {
			if value, ok := constraintPlaceholder(inner); ok {
				return value, true
			}
		}
	case schema.AnyExpression:
		return typePlaceholder(c.OfType)
	case schema.Reference:
		return typePlaceholder(c.OfType)
	}

	return "", false
}

func typePlaceholder(typ cty.Type) (string, bool) {
	switch {
	case typ == cty.String, typ == cty.DynamicPseudoType:
		return `""`, true
	case typ == cty.Number:
		return "0", true
	case typ == cty.Bool:
		return "false", true
	case typ.IsListType(), typ.IsSetType(), typ.IsTupleType():
		return "[]", true
	case typ.IsMapType(), typ.IsObjectType():
		return "{}", true
	}

	return "", false
}

func ctyValueText(value cty.Value) string {
	if value == cty.NilVal || value.IsNull() {
		return "null"
	}

	switch value.Type() {
	case cty.String:
		return strconv.Quote(value.AsString())
	case cty.Bool:
		return strconv.FormatBool(value.True())
	case cty.Number:
		return value.AsBigFloat().Text('f', -1)
	}

	if value.Type().IsListType() || value.Type().IsSetType() || value.Type().IsTupleType() {
		return "[]"
	}
	if value.Type().IsMapType() || value.Type().IsObjectType() {
		return "{}"
	}

	return "null"
}

func blockRange(block *hclsyntax.Block) hcl.Range {
	return hcl.Range{
		Filename: block.TypeRange.Filename,
		Start:    block.TypeRange.Start,
		End:      block.CloseBraceRange.End,
	}
}

func rangeAtOffsets(src []byte, start, end int) protocol.Range {
	return protocol.Range{
		Start: positionAtByte(src, start),
		End:   positionAtByte(src, end),
	}
}

func lineStartOf(src []byte, offset int) int {
	for offset > 0 && src[offset-1] != '\n' {
		offset--
	}

	return offset
}

func lineEndWithNewline(src []byte, offset int) int {
	for offset < len(src) && src[offset] != '\n' {
		offset++
	}
	if offset < len(src) {
		offset++
	}

	return offset
}

// levenshtein returns the edit distance between two strings.
func levenshtein(a, b string) int {
	ar := []rune(a)
	br := []rune(b)

	if len(ar) == 0 {
		return len(br)
	}
	if len(br) == 0 {
		return len(ar)
	}

	previous := make([]int, len(br)+1)
	current := make([]int, len(br)+1)

	for j := range previous {
		previous[j] = j
	}

	for i := 1; i <= len(ar); i++ {
		current[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}

			current[j] = minInt(
				previous[j]+1,
				current[j-1]+1,
				previous[j-1]+cost,
			)
		}
		previous, current = current, previous
	}

	return previous[len(br)]
}

func minInt(values ...int) int {
	result := values[0]
	for _, value := range values[1:] {
		if value < result {
			result = value
		}
	}

	return result
}
