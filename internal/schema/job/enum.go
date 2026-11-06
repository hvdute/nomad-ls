package job

import (
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

// stringEnum returns an enum constraint for a string attribute. The
// AnyExpression entry is the escape hatch which keeps expressions such as
// var.x valid for fields whose values cannot be fully enumerated by the
// schema (for example network.mode = "cni/<name>").
func stringEnum(values ...string) schema.OneOf {
	constraints := make(schema.OneOf, 0, len(values)+1)
	for _, value := range values {
		constraints = append(constraints, schema.LiteralValue{Value: cty.StringVal(value)})
	}

	return append(constraints, schema.AnyExpression{OfType: cty.String})
}
