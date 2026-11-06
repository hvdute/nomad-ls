package job

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

var JobSchema = withDocsLinks(withDynamicBlocks(&schema.BodySchema{
	DocsLink: &schema.DocsLink{URL: docsBase + "job"},
	HoverURL: docsBase + "job",
	Attributes: map[string]*schema.AttributeSchema{
		"all_at_once": {
			Description:  lang.PlainText("Controls whether the scheduler can make partial placements if optimistic scheduling resulted in an oversubscribed node. This does not control whether all allocations for the job, where all would be the desired count for each task group, must be placed atomically. This should only be used for special circumstances."),
			DefaultValue: schema.DefaultValue{Value: cty.BoolVal(false)},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Bool},
				schema.AnyExpression{OfType: cty.Bool},
			},
			IsOptional: true,
		},
		"datacenters": {
			Description:  lang.Markdown("A list of datacenters in the region which are eligible for task placement. This field allows wildcard globbing through the use of * for multi-character matching. The default value is [\"*\"], which allows the job to be placed in any available datacenter."),
			DefaultValue: schema.DefaultValue{Value: cty.ListVal([]cty.Value{cty.StringVal("*")})},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.List(cty.String)},
				schema.AnyExpression{OfType: cty.List(cty.String)},
			},
			IsOptional: true,
		},
		"node_pool": {
			Description: lang.Markdown("Specifies the node pool to place the job in. The node pool must exist when the job is registered. Defaults to \"default\"."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"name": {
			Description: lang.PlainText("Specifies a name for the job, which otherwise defaults to the job ID."),
			IsOptional:  true,
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
		},
		"namespace": {
			Description:  lang.PlainText("The namespace in which to execute the job."),
			DefaultValue: schema.DefaultValue{Value: cty.StringVal("default")},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"meta": {
			Description: lang.Markdown("Specifies a key-value map that annotates with user-defined metadata. Both the block form and the object assignment form are accepted."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Map(cty.String)},
				schema.AnyExpression{OfType: cty.Map(cty.String)},
			},
			IsOptional: true,
		},
		"priority": {
			Description:  lang.Markdown("Specifies the job priority which is used to prioritize scheduling and access to resources. Must be between 1 and `job_max_priority` inclusively, with a larger value corresponding to a higher priority. If value 0 is provided this will fallback to `job_default_priority`. Priority only has an effect when job preemption is enabled. It does not have an effect on which of multiple pending jobs is run first."),
			DefaultValue: schema.DefaultValue{Value: cty.NumberIntVal(50)},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional: true,
		},
		"region": {
			Description:  lang.PlainText("The region in which to execute the job."),
			DefaultValue: schema.DefaultValue{Value: cty.StringVal("global")},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"type": {
			Description:  lang.PlainText("Specifies the Nomad scheduler to use. Nomad provides the `service`, `system`, `batch`, and `sysbatch` schedulers."),
			DefaultValue: schema.DefaultValue{Value: cty.StringVal("service")},
			Constraint:   stringEnum("service", "system", "batch", "sysbatch"),
			IsOptional:   true,
		},
		"id": {
			Description: lang.Markdown("Specifies the ID of the job, overriding the ID derived from the `job` block label.\n\nThis is an undocumented API field: it is accepted by Nomad but is not described in the job specification documentation. Prefer the `job` block label."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"constraint": {
			Description: lang.Markdown("This can be provided multiple times to define additional constraints. See the [Nomad constraint reference](https://developer.hashicorp.com/nomad/docs/job-specification/constraint) for more details."),
			Body:        ConstraintSchema,
		},
		"affinity": {
			Description: lang.Markdown("This can be provided multiple times to define preferred placement criteria. See the [Nomad affinity reference](https://developer.hashicorp.com/nomad/docs/job-specification/affinity) for more details."),
			Body:        AffinitySchema,
		},
		"spread": {
			Description: lang.PlainText("This can be provided multiple times to define criteria for spreading allocations across a node attribute or metadata. See the [Nomad spread reference](https://developer.hashicorp.com/nomad/docs/job-specification/spread) for more details."),
			Body:        SpreadSchema,
		},
		"task": taskBlockSchema(lang.Markdown("Specifies a task to run at the job level. Nomad wraps job-level tasks in an implicit group whose name is derived from the task name, so a job can define either `group` blocks or direct `task` blocks."), 0),
		"group": {
			Description: lang.PlainText("Specifies the start of a group of tasks. This can be provided multiple times to define additional groups. Group names must be unique within the job file."),
			Body:        GroupSchema,
			Labels: []*schema.LabelSchema{
				{
					Name: "name",
				},
			},
			// A job may define group blocks or direct task blocks, so neither
			// block can be marked as required here.
		},
		"meta": {
			Description: lang.PlainText("Specifies a key-value map that annotates with user-defined metadata."),
			Body:        MetaSchema,
		},
		"migrate": {
			Description: lang.PlainText("Specifies the groups strategy for migrating off of draining nodes. If omitted, a default migration strategy is applied. Only service jobs with a count greater than 1 support migrate blocks."),
			Body:        MigrateSchema,
		},
		"multiregion": {
			Description: lang.Markdown("Specifies that the job is deployed to multiple regions, and how the rollout across those regions is performed."),
			Body:        MultiregionSchema,
		},
		"parameterized": {
			Description: lang.PlainText("Specifies the job as a parameterized job such that it can be dispatched against."),
			Body:        ParameterizedSchema,
		},
		"periodic": {
			Description: lang.PlainText("Allows the job to be scheduled at fixed times, dates or intervals."),
			Body:        PeriodicSchema,
		},
		"reschedule": {
			Description: lang.PlainText("Allows to specify a rescheduling strategy. Nomad will then attempt to schedule the task on another node if any of its allocation statuses become \"failed\"."),
			Body:        RescheduleSchema,
		},
		"ui": {
			Description: lang.Markdown("Configures the job's appearance in the Nomad Web UI, including a Markdown description and header links.\n\nSee the [`ui` block](https://developer.hashicorp.com/nomad/docs/job-specification/ui) documentation for more details."),
			Body:        UISchema,
		},
		"update": {
			Description: lang.PlainText("Specifies the task's update strategy. When omitted, a default update strategy is applied."),
			Body:        UpdateSchema,
		},
		"vault": {
			Description: lang.PlainText("Specifies the set of Vault policies required by all tasks in this job."),
			Body:        VaultSchema,
		},
		"secret": {
			Description: lang.PlainText("Specifies a secret to expose to the tasks of the job. A `secret` block defined at the job level is inherited by tasks that do not define their own secrets."),
			Labels: []*schema.LabelSchema{
				{Name: "name"},
			},
			Body: SecretSchema,
		},
	},
	Description: lang.Markdown("The `job` block is the top-most configuration option in the job specification. A job is a declarative specification of tasks that Nomad should run. Jobs have one or more task groups, which are themselves collections of one or more tasks. Job names are unique per [region](https://nomad/docs/deploy/clusters/federate-regions) or [namespace](https://developer.hashicorp.com/nomad/docs/govern/namespaces).\n\n```hcl\njob \"example\" {\n  datacenters = [\"dc1\"]\n  type        = \"service\"\n\n  group \"cache\" {\n    task \"redis\" {\n      driver = \"docker\"\n\n      config {\n        image = \"redis:7\"\n      }\n    }\n  }\n}\n```"),
}))
