package job

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/loczek/nomad-ls/internal/schema/job/drivers"
	"github.com/zclconf/go-cty/cty"
)

var GroupSchema = &schema.BodySchema{
	Description: lang.Markdown("A group is a collection of tasks that are co-scheduled on a single Nomad client. All tasks in a group share the same allocation and network namespace.\n\n```hcl\ngroup \"cache\" {\n  count = 2\n\n  network {\n    port \"http\" {\n      to = 6379\n    }\n  }\n\n  task \"redis\" {\n    driver = \"docker\"\n\n    config {\n      image = \"redis:7\"\n    }\n  }\n}\n```"),
	DocsLink: &schema.DocsLink{
		URL: "https://developer.hashicorp.com/nomad/docs/job-specification/group",
	},
	Attributes: map[string]*schema.AttributeSchema{
		"count": {
			Description: lang.Markdown("Specifies the number of instances that should be running under for this group. This value must be non-negative. This defaults to the `min` value specified in the [`scaling`](https://developer.hashicorp.com/nomad/docs/job-specification/scaling) block, if present; otherwise, this defaults to `1`."),
			DefaultValue: schema.DefaultValue{
				Value: cty.NumberIntVal(1),
			},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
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
		"shutdown_delay": {
			Description: lang.PlainText("Specifies the duration to wait when stopping a group's tasks. The delay occurs between Consul or Nomad service deregistration and sending each task a shutdown signal. Ideally, services would fail health checks once they receive a shutdown signal. Alternatively, shutdown_delay may be set to give in-flight requests time to complete before shutting down. A group level shutdown_delay will run regardless if there are any defined group services and only applies to these services. In addition, tasks may have their own shutdown_delay which waits between de-registering task services and stopping the task."),
			DefaultValue: schema.DefaultValue{
				Value: cty.StringVal("0s"),
			},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"max_run_duration": {
			Description: lang.Markdown("Specifies the maximum duration a task group is allowed to run before Nomad stops it. This is only valid for `batch` and `sysbatch` jobs, and the value is a duration string such as `\"1h\"` or `\"30m\"`. See the [group block documentation](https://developer.hashicorp.com/nomad/docs/job-specification/group#max_run_duration) for more details."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"max_client_disconnect": {
			Description: lang.Markdown("**Deprecated:** this attribute is deprecated since Nomad 1.8 and ignored since Nomad 1.10. Use [`disconnect.lost_after`](https://developer.hashicorp.com/nomad/docs/job-specification/disconnect#lost-after) instead.\n\nSpecifies the maximum duration a client can be disconnected before Nomad considers the allocation lost."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional:   true,
			IsDeprecated: true,
		},
		"stop_after_client_disconnect": {
			Description: lang.Markdown("**Deprecated:** this attribute is deprecated since Nomad 1.8 and ignored since Nomad 1.10. Use [`disconnect.stop_on_client_after`](https://developer.hashicorp.com/nomad/docs/job-specification/disconnect#stop-after) instead.\n\nSpecifies the duration after which a disconnected client stops its allocations."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional:   true,
			IsDeprecated: true,
		},
		"prevent_reschedule_on_lost": {
			Description: lang.Markdown("**Deprecated:** this attribute is deprecated since Nomad 1.8 and ignored since Nomad 1.10. Use [`disconnect.replace`](https://developer.hashicorp.com/nomad/docs/job-specification/disconnect#replace) instead.\n\nSpecifies whether Nomad is prevented from rescheduling an allocation after the client that runs it is lost."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Bool},
				schema.AnyExpression{OfType: cty.Bool},
			},
			IsOptional:   true,
			IsDeprecated: true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"constraint": {
			Description: lang.PlainText("This can be provided multiple times to define additional constraints."),
			Body:        ConstraintSchema,
		},
		"affinity": {
			Description: lang.PlainText("This can be provided multiple times to define preferred placement criteria."),
			Body:        AffinitySchema,
		},
		"spread": {
			Description: lang.Markdown("This can be provided multiple times to define criteria for spreading allocations across a node attribute or metadata. See the [Nomad spread reference](https://developer.hashicorp.com/nomad/docs/job-specification/spread) for more details."),
			Body:        SpreadSchema,
		},
		"consul": {
			Description: lang.Markdown("Specifies Consul configuration options specific to the group. These options will be applied to all tasks and services in the group unless a task has its own `consul` block."),
			Body:        ConsulSchema,
		},
		"ephemeral_disk": {
			Description: lang.PlainText("Specifies the ephemeral disk requirements of the group. Ephemeral disks can be marked as sticky and support live data migrations."),
			Body:        EphemeralDiskSchema,
		},
		"disconnect": {
			Description: lang.PlainText("Specifies the disconnect strategy for the server and client for all tasks in this group in case of a network partition. The tasks can be left unconnected, stopped or replaced when the client disconnects. The policy for reconciliation in case the client regains connectivity is also specified here."),
			Body:        DisconnectSchema,
		},
		"meta": {
			Description: lang.PlainText("Specifies a key-value map that annotates the group with user-defined metadata."),
			Body:        MetaSchema,
		},
		"migrate": {
			Description: lang.PlainText("Specifies the group strategy for migrating off of draining nodes. Only service jobs with a count greater than 1 support migrate blocks."),
			Body:        MigrateSchema,
		},
		// TODO: there is no way to make the label optional so it had to be removed
		"network": {
			Description: lang.PlainText("Specifies the network requirements and configuration, including static and dynamic port allocations, for the group."),
			Body:        NetworkSchema,
		},
		"reschedule": {
			Description: lang.PlainText("Allows to specify a rescheduling strategy. Nomad will then attempt to schedule the task on another node if any of the group allocation statuses become \"failed\"."),
			Body:        RescheduleSchema,
		},
		"restart": {
			Description: lang.PlainText("Specifies the restart policy for all tasks in this group. If omitted, a default policy exists for each job type, which can be found in the [restart block documentation](https://developer.hashicorp.com/nomad/docs/job-specification/restart)."),
			Body:        RestartSchema,
		},
		"service": {
			Description: lang.Markdown("Specifies integrations with Nomad or [Consul](https://developer.hashicorp.com/nomad/docs/configuration/consul) for service discovery. Nomad automatically registers each service when an allocation is started and de-registers them when the allocation is destroyed."),
			Body:        ServiceSchema,
		},
		"scaling": {
			Description: lang.Markdown("Configures the horizontal autoscaling policy for the task group. Nomad evaluates the policy but the external [Nomad Autoscaler](https://developer.hashicorp.com/nomad/tools/autoscaling) performs the actual scaling."),
			Body:        ScalingSchema,
		},
		"secret": {
			Description: lang.PlainText("Specifies a secret to expose to all tasks in this group. A `secret` block defined at the group level is inherited by tasks that do not define their own secrets."),
			Labels: []*schema.LabelSchema{
				{Name: "name"},
			},
			Body: SecretSchema,
		},
		"task": taskBlockSchema(lang.PlainText("Specifies one or more tasks to run within this group. This can be specified multiple times, to add a task as part of the group."), 1),
		"update": {
			Description: lang.PlainText("Specifies the task's update strategy. When omitted, a default update strategy is applied."),
			Body:        UpdateSchema,
		},
		"vault": {
			Description: lang.PlainText("Specifies the set of Vault policies required by all tasks in this group. Overrides a `vault` block set at the `job` level."),
			Body:        VaultSchema,
		},
		"volume": {
			Description: lang.PlainText("Specifies the volumes that are required by tasks within the group."),
			Body:        VolumeSchema,
			Labels: []*schema.LabelSchema{
				{
					Name: "name",
				},
			},
		},
	},
}

// taskBlockSchema describes a `task` block. Job-level tasks are wrapped in an
// implicit group by Nomad, so the same block schema is used at both levels.
func taskBlockSchema(description lang.MarkupContent, minItems uint64) *schema.BlockSchema {
	return &schema.BlockSchema{
		Description: description,
		Labels: []*schema.LabelSchema{
			{Name: "name"},
		},
		Body: TaskSchema,
		DependentBody: map[schema.SchemaKey]*schema.BodySchema{
			attrKey("docker"):   createConfigSchema(drivers.DockerDriverSchema),
			attrKey("exec"):     createConfigSchema(drivers.ExecDriverSchema),
			attrKey("raw_exec"): createConfigSchema(drivers.RawExecDriverSchema),
			attrKey("java"):     createConfigSchema(drivers.JavaDriverSchema),
			attrKey("qemu"):     createConfigSchema(drivers.QemuDriverSchema),
		},
		MinItems: minItems,
	}
}

func attrKey(value string) schema.SchemaKey {
	return schema.NewSchemaKey(schema.DependencyKeys{
		Attributes: []schema.AttributeDependent{
			{
				Name: "driver",
				Expr: schema.ExpressionValue{Static: cty.StringVal(value)},
			},
		},
	})
}

func createConfigSchema(innerBody *schema.BodySchema) *schema.BodySchema {
	var innerTask = TaskSchema.Copy()

	var driverConfig = &schema.BlockSchema{
		Description: lang.PlainText("Specifies the driver configuration, which is passed directly to the driver to start the task. The details of configurations are specific to each driver, so please see specific driver documentation for more information."),
		Body:        innerBody,
	}

	innerTask.Blocks["config"] = driverConfig

	return innerTask
}
