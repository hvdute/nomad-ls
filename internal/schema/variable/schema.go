package variable

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

// RootSchema is the schema for a Nomad Variables document in the format
// accepted by `nomad var put -f`. It is not the job `-var-file` format; job
// variable files use the nomad-job-vars document kind.
var RootSchema = &schema.BodySchema{
	Description: lang.Markdown("A Nomad Variables specification used with `nomad var put -f`. The file sets `path`, an optional `namespace`, and an `items` block with the Variable's key-value pairs. This is **not** a job `-var-file`; job variable files use the `nomad-job-vars` document kind."),
	Attributes: map[string]*schema.AttributeSchema{
		"path": {
			Description: lang.Markdown("The path to the variable being defined. If empty it must be specified on the command line."),
			Constraint:  schema.LiteralType{Type: cty.String},
			IsOptional:  true,
		},
		"namespace": {
			Description: lang.Markdown("The namespace of the variable. May be overridden by the `-namespace` command line flag or `NOMAD_NAMESPACE` environment variable."),
			Constraint:  schema.LiteralType{Type: cty.String},
			IsOptional:  true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"items": {
			Description: lang.Markdown("Specifies the key-value pairs stored in the Variable. Nomad requires at least one item."),
			MinItems:    1,
			MaxItems:    1,
			Body: &schema.BodySchema{
				AnyAttribute: &schema.AttributeSchema{
					Description: lang.Markdown("A key-value pair stored in the Variable."),
					Constraint:  schema.LiteralType{Type: cty.String},
				},
			},
		},
	},
}
