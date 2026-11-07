package acl

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

var HostVolumeDenyCapability = schema.LiteralValue{
	Value:       cty.StringVal("deny"),
	Description: lang.Markdown("Do not allow a user to mount a volume in any way."),
}
var HostVolumeMountReadOnlyCapability = schema.LiteralValue{
	Value:       cty.StringVal("mount-readonly"),
	Description: lang.Markdown("Only allow the user to mount the volume as `readonly`"),
}
var HostVolumeMountReadWriteCapability = schema.LiteralValue{
	Value:       cty.StringVal("mount-readwrite"),
	Description: lang.Markdown("Allow the user to mount the volume as `readonly` or `readwrite` if the `host_volume` configuration allows it."),
}

var HostVolumeSchema = &schema.BodySchema{
	Description: lang.Markdown("Grants access to one dynamic host volume. Nomad accepts a shorthand `policy` attribute, a fine-grained `capabilities` list, or both."),
	Attributes: map[string]*schema.AttributeSchema{
		"policy": {
			Description: lang.Markdown("Specifies the shorthand policy level for the host volume. Either `policy` or `capabilities` must be set."),
			Constraint: schema.OneOf{
				ReadPolicy,
				WritePolicy,
				DenyPolicy,
			},
			IsOptional: true,
		},
		"capabilities": {
			Description: lang.Markdown("Specifies a list of fine-grained mount capabilities for the host volume. Either `policy` or `capabilities` must be set."),
			Constraint: capabilityList(
				HostVolumeDenyCapability,
				HostVolumeMountReadOnlyCapability,
				HostVolumeMountReadWriteCapability,
			),
			IsOptional: true,
		},
	},
}
