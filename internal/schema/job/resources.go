package job

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

var ResourcesSchema = &schema.BodySchema{
	DocsLink: &schema.DocsLink{
		URL: "https://developer.hashicorp.com/nomad/docs/job-specification/resources",
	},
	Attributes: map[string]*schema.AttributeSchema{
		"cpu": {
			Description: lang.Markdown("Specifies the CPU required to run this task in MHz."),
			DefaultValue: schema.DefaultValue{
				Value: cty.NumberIntVal(100),
			},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional: true,
		},
		"cores": {
			Description: lang.Markdown("Specifies the number of CPU cores to reserve specifically for the task. This may not be used with `cpu`. The behavior of setting `cores` is specific to each task driver (e.g. [docker](https://developer.hashicorp.com/nomad/docs/deploy/task-driver/docker#cpu), [exec](https://developer.hashicorp.com/nomad/docs/deploy/task-driver/exec#cpu))."),
			DefaultValue: schema.DefaultValue{
				Value: cty.NumberIntVal(0),
			},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional: true,
		},
		"memory": {
			Description: lang.Markdown("Specifies the memory required in MB."),
			DefaultValue: schema.DefaultValue{
				Value: cty.NumberIntVal(300),
			},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional: true,
		},
		"memory_max": {
			Description: lang.Markdown("Optionally, specifies the maximum memory the task may use, if the client has excess memory capacity, in MB. See [Memory Oversubscription](https://developer.hashicorp.com/nomad/docs/job-specification/resources#memory-oversubscription) for more details."),
			DefaultValue: schema.DefaultValue{
				Value: cty.NumberIntVal(300),
			},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional: true,
		},
		"secrets": {
			Description: lang.Markdown("Specifies the size of the [`secrets/`](https://developer.hashicorp.com/nomad/docs/reference/runtime-environment-settings#secrets) directory in MB, on platforms where the directory is a tmpfs. If set, the scheduler adds the `secrets` value to the `memory` value when allocating resources on a client, and this value will be included in the allocated resources shown by the `nomad alloc status` and `nomad node status` commands. If unset, the client will allocate 1 MB of tmpfs space and it will not be counted for scheduling purposes or included in allocated resources. You should not set this value if the workload will be placed on a platform where tmpfs is unsupported, because it will still be counted for scheduling purposes."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional: true,
		},
		"disk": {
			Description: lang.Markdown("**Deprecated:** this attribute is deprecated. Use the [`ephemeral_disk`](https://developer.hashicorp.com/nomad/docs/job-specification/ephemeral_disk) block to request disk space instead.\n\nSpecifies the disk space required in MB."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional:   true,
			IsDeprecated: true,
		},
		"iops": {
			Description: lang.Markdown("**Deprecated:** this attribute is deprecated and is only kept for compatibility with old job files.\n\nSpecifies the IOPS required by the task."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional:   true,
			IsDeprecated: true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"network": {
			Description:  lang.Markdown("**Deprecated:** use the [`network`](https://developer.hashicorp.com/nomad/docs/job-specification/network) block at the `group` level instead.\n\nSpecifies the network requirements of the task."),
			Body:         NetworkSchema,
			IsDeprecated: true,
		},
		"device": {
			Description: lang.Markdown("Specifies the device requirements. This may be repeated to request multiple device types. The device label specifies the device to request and accepts the following forms:\n\n- `<device_type>`: If a single value is given, it is assumed to be the device type, such as \"gpu\", or \"fpga\"\n- `<vendor>/<device_type>`: If two values are given separated by a /, the given device type will be selected, constraining on the provided vendor. Examples include \"nvidia/gpu\" or \"amd/gpu\"\n- `<vendor>/<device_type>/<model>`: If three values are given separated by a /, the given device type will be selected, constraining on the provided vendor, and model name. Examples include \"nvidia/gpu/1080ti\" or \"nvidia/gpu/2080ti\""),
			Labels: []*schema.LabelSchema{
				{Name: "name"},
			},
			Body: DeviceSchema,
		},
		"numa": {
			Description: lang.Markdown("Specifies the NUMA scheduling preference for the task. Requires the use of `cores`."),
			Body:        NumaSchema,
		},
	},
}

var DeviceSchema = &schema.BodySchema{
	Attributes: map[string]*schema.AttributeSchema{
		"count": {
			Description: lang.Markdown("Specifies the number of instances of the given device that are required."),
			DefaultValue: schema.DefaultValue{
				Value: cty.NumberIntVal(1),
			},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional: true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"constraint": {
			Description: lang.Markdown("Constraints to restrict which devices are eligible. This can be provided multiple times to define additional constraints. See below for available attributes."),
			Body:        ConstraintSchema,
			MinItems:    1,
		},
		"affinity": {
			Description: lang.Markdown("Affinity to specify a preference for which devices get selected. This can be provided multiple times to define additional affinities. See below for available attributes."),
			Body:        AffinitySchema,
		},
	},
}
