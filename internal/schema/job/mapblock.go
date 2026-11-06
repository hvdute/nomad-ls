package job

import (
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

// mapBlockBody describes the body of a block that Nomad decodes into a map.
// Such a block has no labels: each attribute is one map entry and its value
// has the map's element type.
func mapBlockBody(valueType cty.Type) *schema.BodySchema {
	if valueType.Equals(cty.DynamicPseudoType) {
		return &schema.BodySchema{
			AnyAttribute: &schema.AttributeSchema{
				Constraint: schema.AnyExpression{OfType: cty.DynamicPseudoType},
				IsOptional: true,
			},
		}
	}

	return &schema.BodySchema{
		AnyAttribute: &schema.AttributeSchema{
			Constraint: schema.OneOf{
				schema.LiteralType{Type: valueType},
				schema.AnyExpression{OfType: valueType},
			},
			IsOptional: true,
		},
	}
}
