package acl

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

var NodePoolDenyCapability = schema.LiteralValue{
	Value:       cty.StringVal("deny"),
	Description: lang.Markdown("forbids node pools to be read or modified. Deny takes precedence when multiple policies are associated with a token."),
}
var NodePoolDeleteCapability = schema.LiteralValue{
	Value:       cty.StringVal("delete"),
	Description: lang.Markdown("allows node pools to be deleted."),
}
var NodePoolReadCapability = schema.LiteralValue{
	Value:       cty.StringVal("read"),
	Description: lang.Markdown("allows node pools to be listed and read."),
}
var NodePoolWriteCapability = schema.LiteralValue{
	Value:       cty.StringVal("write"),
	Description: lang.Markdown("allows node pools to be created and updated."),
}

var NodePoolSchema = &schema.BodySchema{
	Description: lang.Markdown("Grants access to one node pool. Nomad accepts a shorthand `policy` attribute, a fine-grained `capabilities` list, or both."),
	Attributes: map[string]*schema.AttributeSchema{
		"policy": {
			Description: lang.Markdown("Specifies the shorthand policy level for the node pool. Either `policy` or `capabilities` must be set."),
			Constraint: schema.OneOf{
				ReadPolicy,
				WritePolicy,
				DenyPolicy,
			},
			IsOptional: true,
		},
		"capabilities": {
			Description: lang.Markdown("Specifies a list of fine-grained capabilities for the node pool. Either `policy` or `capabilities` must be set."),
			Constraint: capabilityList(
				NodePoolDenyCapability,
				NodePoolDeleteCapability,
				NodePoolReadCapability,
				NodePoolWriteCapability,
			),
			IsOptional: true,
		},
	},
}
