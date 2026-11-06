package resourceQuota

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	schemautils "github.com/loczek/nomad-ls/internal/schemaUtils"
	"github.com/zclconf/go-cty/cty"
)

const (
	quotaDocsURL = "https://developer.hashicorp.com/nomad/docs/other-specifications/quota"
	numaDocsURL  = "https://developer.hashicorp.com/nomad/docs/job-specification/numa"
)

var RootSchema = &schema.BodySchema{
	DocsLink: &schema.DocsLink{
		URL: quotaDocsURL,
	},
	Attributes: map[string]*schema.AttributeSchema{
		"name": {
			Description: lang.Markdown("The name of the Quota. Nomad uses name to connect the quota a [`Namespace`](https://developer.hashicorp.com/nomad/docs/other-specifications/namespace)."),
			Constraint:  schema.LiteralType{Type: cty.String},
			IsRequired:  true,
		},
		"description": {
			Description: lang.Markdown("A human-readable description."),
			Constraint:  schema.LiteralType{Type: cty.String},
			IsOptional:  true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"limit": {
			Description: QuotaLimitSchema.Description,
			Body:        QuotaLimitSchema,
		},
	},
}

var QuotaLimitSchema = &schema.BodySchema{
	Description: lang.Markdown("Specifies the resource limits for one region. A quota may contain one `limit` block per region."),
	Attributes: map[string]*schema.AttributeSchema{
		"region": {
			Description: lang.Markdown("The Nomad region that the limit applies to."),
			Constraint:  schema.LiteralType{Type: cty.String},
			IsRequired:  true,
		},
		"variables_limit": {
			Description: lang.Markdown("**Deprecated:** this attribute is deprecated and will be removed in Nomad 1.12. Use [`region_limit.storage.variables`](https://developer.hashicorp.com/nomad/docs/other-specifications/quota#variables) instead.\n\nSpecifies the maximum total size in MB of all Nomad variables in the region. A value of zero is unlimited and a negative value disallows variables."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
			// Kept for compatibility with quota files written before
			// region_limit.storage.variables was introduced.
			IsDeprecated: true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"region_limit": {
			Description: RegionLimitSchema.Description,
			Body:        RegionLimitSchema,
			MaxItems:    1,
		},
	},
}

var RegionLimitSchema = &schema.BodySchema{
	Description: lang.Markdown("Specifies the resource limits for all allocations in the region. A value of zero is treated as unlimited and a negative value is treated as fully disallowed."),
	DocsLink: &schema.DocsLink{
		URL: quotaDocsURL,
	},
	Attributes: map[string]*schema.AttributeSchema{
		"cores": {
			Description: lang.Markdown("The limit on total number of CPU cores from all `resources.cores` in the namespace. The [CPU concepts](https://developer.hashicorp.com/nomad/docs/architecture/cpu) documentation has more details on CPU resources."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"cpu": {
			Description: lang.Markdown("The limit on total amount of CPU from all `resources.cpu` in the namespace."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"memory": {
			Description: lang.Markdown("The limit on total mount of memory in MB from all `resources.memory` in the namespace."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"memory_max": {
			Description: lang.Markdown("The limit on total mount of hard memory limits in MB from all `resources.memory_max` in the namespace."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"secrets": {
			Description: lang.Markdown("The limit on total amount of `secrets` in MB from all `resources.secrets` in the namespace."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"device": {
			Description: DeviceSchema.Description,
			Body:        DeviceSchema,
			Labels: []*schema.LabelSchema{
				{Name: "name"},
			},
		},
		"numa": {
			Description: NumaSchema.Description,
			Body:        NumaSchema,
			MaxItems:    1,
		},
		"storage": {
			Description: StorageSchema.Description,
			Body:        StorageSchema,
			MaxItems:    1,
		},
		"node_pool": {
			Description: NodePoolSchema.Description,
			Body:        NodePoolSchema,
			Labels: []*schema.LabelSchema{
				{Name: "name"},
			},
		},
	},
}

var DeviceSchema = &schema.BodySchema{
	Description: lang.Markdown("Specifies the quota for a device by its name and vendor, such as `nvidia/gpu`."),
	DocsLink: &schema.DocsLink{
		URL: quotaDocsURL,
	},
	Attributes: map[string]*schema.AttributeSchema{
		"count": {
			Description: lang.Markdown("How many of this device may be used."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
	},
}

var NumaSchema = &schema.BodySchema{
	Description: lang.Markdown("Configures the NUMA scheduling preference for allocations in the namespace." + schemautils.Divider + schemautils.EnterpriseOnly),
	DocsLink: &schema.DocsLink{
		URL: numaDocsURL,
	},
	Attributes: map[string]*schema.AttributeSchema{
		"affinity": {
			Description: lang.Markdown("Specifies the strategy Nomad uses when selecting CPU cores. Possible values are `none`, `prefer`, or `require`."),
			Constraint: schema.OneOf{
				schema.LiteralValue{Value: cty.StringVal("none")},
				schema.LiteralValue{Value: cty.StringVal("prefer")},
				schema.LiteralValue{Value: cty.StringVal("require")},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"devices": {
			Description: lang.Markdown("Specifies which devices must be colocated on the same NUMA node, along with the allocated CPU cores. May only be used with `affinity = \"require\"`."),
			Constraint:  schema.LiteralType{Type: cty.List(cty.String)},
			IsOptional:  true,
		},
	},
}

var StorageSchema = &schema.BodySchema{
	Description: lang.Markdown("Configures storage limits for the namespace."),
	DocsLink: &schema.DocsLink{
		URL: quotaDocsURL,
	},
	Attributes: map[string]*schema.AttributeSchema{
		"host_volumes": {
			Description: lang.Markdown("Maximum total size of all [dynamic host volumes](https://developer.hashicorp.com/nomad/docs/other-specifications/volume/host) in MiB. The default `0` means unlimited, and `-1` means variables are fully disabled. This field accepts human-friendly string inputs such as \"100 GiB\". The quota for host volumes is enforced at the time the volume is created via `volume create`."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.LiteralType{Type: cty.String},
			},
			IsOptional: true,
		},
		"variables": {
			Description: lang.Markdown("Maximum total size of all Nomad [variables](https://developer.hashicorp.com/nomad/docs/concepts/variables) in MiB. The default `0` means unlimited, and `-1` means variables are fully disabled. This field accepts human-friendly string inputs such as \"100 GiB\"."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.LiteralType{Type: cty.String},
			},
			IsOptional: true,
		},
	},
}

var NodePoolSchema = &schema.BodySchema{
	Description: lang.Markdown("Specifies resource limits for one node pool. A `region_limit` may contain one `node_pool` block per node pool."),
	DocsLink: &schema.DocsLink{
		URL: quotaDocsURL,
	},
	Attributes: map[string]*schema.AttributeSchema{
		"cores": {
			Description: lang.Markdown("The limit on total number of CPU cores used in the node pool. The [CPU concepts](https://developer.hashicorp.com/nomad/docs/architecture/cpu) documentation has more details on CPU resources."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"cpu": {
			Description: lang.Markdown("The limit on total amount of CPU used in the node pool."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"memory": {
			Description: lang.Markdown("The limit on total amount of memory in MB used in the node pool."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"memory_max": {
			Description: lang.Markdown("The limit on total amount of hard memory limits in MB used in the node pool."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"secrets": {
			Description: lang.Markdown("The limit on total amount of `secrets` in MB used in the node pool."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"device": {
			Description: DeviceSchema.Description,
			Body:        DeviceSchema,
			Labels: []*schema.LabelSchema{
				{Name: "name"},
			},
		},
		"numa": {
			Description: NumaSchema.Description,
			Body:        NumaSchema,
			MaxItems:    1,
		},
		"storage": {
			Description: StorageSchema.Description,
			Body:        StorageSchema,
			MaxItems:    1,
		},
	},
}
