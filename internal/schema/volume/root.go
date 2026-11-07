package volume

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

// RootSchema is the fallback body for the nomad-volume document kind. A
// volume spec is either a CSI volume (`type = "csi"`) or a dynamic host
// volume (`type = "host"`). When the type is missing or unknown, only the
// type attribute is offered so that no false required-field diagnostics are
// reported for either kind.
var RootSchema = &schema.BodySchema{
	Description: lang.Markdown("A Nomad volume specification. Set `type` to `\"csi\"` for a CSI volume or `\"host\"` for a dynamic host volume. The rest of the schema is selected by the type."),
	Attributes: map[string]*schema.AttributeSchema{
		"type": {
			Description: lang.Markdown("The type of volume. Use `\"csi\"` for a CSI volume or `\"host\"` for a dynamic host volume."),
			Constraint: schema.OneOf{
				schema.LiteralValue{Value: cty.StringVal("csi"), Description: lang.Markdown("A volume managed by a CSI plugin.")},
				schema.LiteralValue{Value: cty.StringVal("host"), Description: lang.Markdown("A dynamic host volume managed by a host volume plugin.")},
			},
			IsRequired: true,
		},
	},
}
