package job

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

// ScalingSchema is shared by the group and task scaling blocks. Nomad also
// accepts an undocumented `type` attribute there, but its valid values depend
// on the parent body ("horizontal" for groups, "vertical_cpu" or "vertical_mem"
// for tasks), so it is not modelled until the two blocks have separate schemas.
var ScalingSchema = &schema.BodySchema{
	Attributes: map[string]*schema.AttributeSchema{
		"min": {
			Description: lang.Markdown("The minimum acceptable count for the task group. This should be honored by the external autoscaler. It will also be honored by Nomad during job updates and scaling operations. Defaults to the specified task group [`count`](https://developer.hashicorp.com/nomad/docs/job-specification/group#count)."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional: true,
		},
		"max": {
			Description: lang.Markdown("The maximum acceptable count for the task group. This should be honored by the external autoscaler. It will also be honored by Nomad during job updates and scaling operations."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsRequired: true,
		},
		"enabled": {
			Description:  lang.Markdown("Whether the scaling policy is enabled. This is intended to allow temporarily disabling an autoscaling policy, and should be honored by the external autoscaler."),
			DefaultValue: schema.DefaultValue{Value: cty.BoolVal(false)},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Bool},
				schema.AnyExpression{OfType: cty.Bool},
			},
			IsOptional: true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		// Note: Opaque to nomad
		"policy": {
			Description: lang.Markdown("The autoscaling policy. This is opaque to Nomad, consumed and parsed only by the external autoscaler. Therefore, its contents are specific to the autoscaler; consult the [Nomad Autoscaler documentation](https://developer.hashicorp.com/nomad/tools/autoscaling/policy) for more details."),
		},
	},
}
