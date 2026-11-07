package custom_validators

import (
	"context"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl-lang/schemacontext"
	"github.com/hashicorp/hcl-lang/validator"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

var _ validator.Validator = (*ACLPolicy)(nil)

// ACLPolicy reports an ACL policy file that declares no policy blocks. Nomad
// rejects such a policy. The validator is registered only for the ACL
// document kind, so it only inspects the root body.
type ACLPolicy struct{}

func (v ACLPolicy) Visit(ctx context.Context, node hclsyntax.Node, nodeSchema schema.Schema) (context.Context, hcl.Diagnostics) {
	var diags hcl.Diagnostics

	body, ok := node.(*hclsyntax.Body)
	if !ok {
		return ctx, diags
	}
	if nestingLevel, ok := schemacontext.BlockNestingLevel(ctx); ok && nestingLevel > 0 {
		return ctx, diags
	}

	if len(body.Blocks) > 0 {
		return ctx, diags
	}

	rng := body.SrcRange
	rng.End = rng.Start

	diags = append(diags, &hcl.Diagnostic{
		Severity: hcl.DiagError,
		Summary:  "Empty ACL policy",
		Detail:   "An ACL policy must declare at least one namespace, node, node_pool, host_volume, agent, operator, quota, plugin, or sentinel block.",
		Subject:  &rng,
	})

	return ctx, diags
}
