package job

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

// VarsSchema is the schema for a job variable file passed to
// `nomad job run -var-file`. Such a file is a flat list of assignments; it
// does not contain blocks and does not declare a job. This is different from
// the Nomad Variables API document kind, which uses `nomad var put -f`.
var VarsSchema = &schema.BodySchema{
	Description: lang.Markdown("A job variable file passed to `nomad job run -var-file` or `nomad job plan -var-file`. The file contains flat attribute assignments such as `dc = \"dc1\"`; they supply values for the `variable` blocks declared in the job spec."),
	AnyAttribute: &schema.AttributeSchema{
		Description: lang.Markdown("A job input variable. The value may be any HCL expression: a literal, a collection, or a reference."),
		Constraint:  schema.AnyExpression{OfType: cty.DynamicPseudoType},
		IsOptional:  true,
	},
}
