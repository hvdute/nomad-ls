package custom_validators

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl-lang/validator"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	schemautils "github.com/loczek/nomad-ls/internal/schemaUtils"
)

var _ validator.Validator = (*Deprecated)(nil)

// Deprecated reports deprecated attributes and blocks as warnings and marks
// the diagnostic so the LSP layer can attach the deprecation tag.
//
// It replaces the hcl-lang validators, which use the summary for the warning
// text and cannot carry a replacement hint or a diagnostic tag.
type Deprecated struct{}

func (v Deprecated) Visit(ctx context.Context, node hclsyntax.Node, nodeSchema schema.Schema) (context.Context, hcl.Diagnostics) {
	var diags hcl.Diagnostics

	switch n := node.(type) {
	case *hclsyntax.Attribute:
		attrSchema, ok := nodeSchema.(*schema.AttributeSchema)
		if !ok || attrSchema == nil || !attrSchema.IsDeprecated {
			return ctx, diags
		}

		return ctx, append(diags, deprecatedDiagnostic(n.Name, attrSchema.Description, n.NameRange))
	case *hclsyntax.Block:
		blockSchema, ok := nodeSchema.(*schema.BlockSchema)
		if !ok || blockSchema == nil || !blockSchema.IsDeprecated {
			return ctx, diags
		}

		return ctx, append(diags, deprecatedDiagnostic(n.Type, blockSchema.Description, n.TypeRange))
	}

	return ctx, diags
}

func deprecatedDiagnostic(name string, description lang.MarkupContent, subject hcl.Range) *hcl.Diagnostic {
	detail := strings.TrimSpace(description.Value)
	if detail == "" {
		detail = "This field is deprecated."
	}

	return &hcl.Diagnostic{
		Severity: hcl.DiagWarning,
		Summary:  fmt.Sprintf("%q is deprecated", name),
		Detail:   detail,
		Subject:  subject.Ptr(),
		Extra:    schemautils.DeprecatedDiagnostic{},
	}
}
