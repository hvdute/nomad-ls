package nodePool

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	schemautils "github.com/loczek/nomad-ls/internal/schemaUtils"
	"github.com/zclconf/go-cty/cty"
)

const (
	schedulerDocsURL = "https://developer.hashicorp.com/nomad/docs/other-specifications/node-pool#scheduler_config"
	batchQueueDocs   = "https://developer.hashicorp.com/nomad/docs/other-specifications/node-pool#batch_queue"
)

var RootSchema = &schema.BodySchema{
	Blocks: map[string]*schema.BlockSchema{
		"node_pool": {
			Description: NodePoolSchema.Description,
			Labels: []*schema.LabelSchema{
				{Name: "name"},
			},
			Body: NodePoolSchema,
		},
	},
}

var NodePoolSchema = &schema.BodySchema{
	DocsLink: &schema.DocsLink{
		URL: "https://developer.hashicorp.com/nomad/docs/other-specifications/node-pool",
	},
	Attributes: map[string]*schema.AttributeSchema{
		"description": {
			Description: lang.Markdown("Sets a human readable description for the node pool."),
			Constraint:  schema.LiteralType{Type: cty.String},
			IsOptional:  true,
		},
		"node_identity_ttl": {
			Description: lang.Markdown("Sets the TTL for node identities issued to nodes in this node pool. The value must be a valid duration string (e.g. \"30m\", \"1h\", \"24h\"). If not set, the default value is \"24h\""),
			Constraint:  schema.LiteralType{Type: cty.String},
			IsOptional:  true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"meta": {
			Description: lang.Markdown("Sets optional metadata on the node pool, defined as key-value pairs. The scheduler does not use node pool metadata as part of scheduling."),
			Body: &schema.BodySchema{
				AnyAttribute: &schema.AttributeSchema{
					Constraint: schema.LiteralType{Type: cty.String},
					IsOptional: true,
				},
			},
		},
		"scheduler_config": {
			Description: SchedulerConfigSchema.Description,
			Body:        SchedulerConfigSchema,
			MaxItems:    1,
		},
		"batch_queue": {
			Description: BatchQueueSchema.Description,
			Body:        BatchQueueSchema,
			MaxItems:    1,
		},
	},
}

var SchedulerConfigSchema = &schema.BodySchema{
	Description: lang.Markdown("Configures how the scheduler places allocations for workloads in the node pool. See the [scheduler configuration documentation](" + schedulerDocsURL + ") for more details." + schemautils.Divider + schemautils.EnterpriseOnly),
	DocsLink: &schema.DocsLink{
		URL: schedulerDocsURL,
	},
	Attributes: map[string]*schema.AttributeSchema{
		"scheduler_algorithm": {
			Description: lang.Markdown("Specifies the scheduling algorithm used for the node pool. `binpack` packs allocations onto the fewest possible nodes, while `spread` distributes them across nodes. Defaults to the cluster-level scheduler algorithm."),
			Constraint: schema.OneOf{
				schema.LiteralValue{Value: cty.StringVal("binpack")},
				schema.LiteralValue{Value: cty.StringVal("spread")},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"memory_oversubscription_enabled": {
			Description: lang.Markdown("Enables memory oversubscription for the node pool. When enabled, allocations may be scheduled on nodes that do not have enough unreserved memory, based on the job's `memory_max` value."),
			Constraint:  schema.LiteralType{Type: cty.Bool},
			IsOptional:  true,
		},
	},
}

var BatchQueueSchema = &schema.BodySchema{
	Description: lang.Markdown("**Experimental:** configures the batch job queue for the node pool. This block is experimental in Nomad 2.1 and its configuration may change in a future release. See the [batch queue documentation](" + batchQueueDocs + ") for more details."),
	DocsLink: &schema.DocsLink{
		URL: batchQueueDocs,
	},
	Attributes: map[string]*schema.AttributeSchema{
		"constraint_timeout": {
			Description: lang.Markdown("Specifies how long a queued batch job waits for its constraints to be evaluated before it is rescheduled. The value is a duration string such as `\"10m\"`."),
			Constraint:  schema.LiteralType{Type: cty.String},
			IsOptional:  true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"fifo": {
			Description: lang.Markdown("Enables first-in, first-out scheduling for the batch queue. When present, queued jobs are scheduled in the order they were submitted."),
			Body:        &schema.BodySchema{},
			MaxItems:    1,
		},
		"dynamic_priority": {
			Description: DynamicPrioritySchema.Description,
			Body:        DynamicPrioritySchema,
			MaxItems:    1,
		},
	},
}

var DynamicPrioritySchema = &schema.BodySchema{
	Description: lang.Markdown("Configures a dynamic priority queue. Queued jobs receive a priority calculated from tenant fairshare, job age, and job size."),
	Attributes: map[string]*schema.AttributeSchema{
		"calc_interval": {
			Description:  lang.Markdown("Specifies how often the queue recalculates priorities. The value is a duration string such as `\"30s\"`."),
			DefaultValue: schema.DefaultValue{Value: cty.StringVal("30s")},
			Constraint:   schema.LiteralType{Type: cty.String},
			IsOptional:   true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"tenant_fairshare": {
			Description: TenantFairshareSchema.Description,
			Body:        TenantFairshareSchema,
			MaxItems:    1,
		},
		"age": {
			Description: AgeSchema.Description,
			Body:        AgeSchema,
			MaxItems:    1,
		},
		"job_size": {
			Description: JobSizeSchema.Description,
			Body:        JobSizeSchema,
			MaxItems:    1,
		},
	},
}

var TenantFairshareSchema = &schema.BodySchema{
	Description: lang.Markdown("Configures how jobs are grouped into tenants and how each tenant's resource usage affects the priority of its queued jobs."),
	Attributes: map[string]*schema.AttributeSchema{
		"tenant_type": {
			Description: lang.Markdown("Specifies how jobs are categorized into tenants. `namespace` groups jobs by namespace. `metadata` groups jobs by the value of the metadata key given in `metadata_key`."),
			Constraint: schema.OneOf{
				schema.LiteralValue{Value: cty.StringVal("namespace")},
				schema.LiteralValue{Value: cty.StringVal("metadata")},
			},
			IsRequired: true,
		},
		"metadata_key": {
			Description: lang.Markdown("Specifies the job `meta` key whose value identifies the tenant. Each unique value is treated as a separate tenant. Only valid when `tenant_type = \"metadata\"`."),
			Constraint:  schema.LiteralType{Type: cty.String},
			IsOptional:  true,
		},
		"cpu_weight": {
			Description: lang.Markdown("Determines how much a tenant's CPU usage affects the priority of all of its queued jobs."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsRequired:  true,
		},
		"memory_weight": {
			Description: lang.Markdown("Determines how much a tenant's memory usage affects the priority of all of its queued jobs."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsRequired:  true,
		},
		"exclude_alloc_statuses": {
			Description: lang.Markdown("Specifies the allocation statuses to exclude from tenant resource usage calculations, such as `complete` or `failed`."),
			Constraint:  schema.LiteralType{Type: cty.List(cty.String)},
			IsOptional:  true,
		},
	},
}

var AgeSchema = &schema.BodySchema{
	Description: lang.Markdown("Configures how the age of a queued job affects its priority."),
	Attributes: map[string]*schema.AttributeSchema{
		"weight": {
			Description: lang.Markdown("Determines how much the job's age affects its priority."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"max": {
			Description: lang.Markdown("Specifies the top end of the age calculation for a job, past which the age weight is capped. The value is a duration string such as `\"1h\"`."),
			Constraint:  schema.LiteralType{Type: cty.String},
			IsOptional:  true,
		},
	},
}

var JobSizeSchema = &schema.BodySchema{
	Description: lang.Markdown("Configures how the resource size of a queued job affects its priority."),
	Attributes: map[string]*schema.AttributeSchema{
		"cpu_weight": {
			Description: lang.Markdown("Determines how much a job's requested CPU affects its priority. `cpu_max` is required when this is set."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"cpu_max": {
			Description: lang.Markdown("Specifies the top end of the CPU value for a job, past which the CPU weight is capped. Must be set when `cpu_weight` is set."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"memory_weight": {
			Description: lang.Markdown("Determines how much a job's requested memory affects its priority. `memory_max` is required when this is set."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
		"memory_max": {
			Description: lang.Markdown("Specifies the top end of the memory value for a job, past which the memory weight is capped. Must be set when `memory_weight` is set."),
			Constraint:  schema.LiteralType{Type: cty.Number},
			IsOptional:  true,
		},
	},
}
