package job

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	schemautils "github.com/loczek/nomad-ls/internal/schemaUtils"
	"github.com/zclconf/go-cty/cty"
)

var ScheduleSchema = &schema.BodySchema{
	Description: lang.PlainText("Time based task execution is enabled by using the schedule block. The schedule block controls when a task is allowed to be running." + schemautils.Divider + schemautils.EnterpriseOnly),
	Blocks: map[string]*schema.BlockSchema{
		"cron": {
			Description: lang.Markdown("Specifies when the task should start and stop. The `start` and `end` cron expressions define the allowed running window."),
			Body:        CronSchema,
		},
	},
}

var CronSchema = &schema.BodySchema{
	Attributes: map[string]*schema.AttributeSchema{
		"start": {
			Description: lang.Markdown("When the task should be started. Specified in 6 field [cron format](https://github.com/hashicorp/cronexpr#implementation) (no seconds) without `,` or `/` characters."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsRequired: true,
		},
		"end": {
			Description: lang.Markdown("When the task should be stopped ([`kill_signal`](https://developer.hashicorp.com/nomad/docs/job-specification/task#kill_signal) and [`kill_timeout`](https://developer.hashicorp.com/nomad/docs/job-specification/task#kill_timeout) apply). Specified in 2 field [cron format](https://github.com/hashicorp/cronexpr#implementation) (minute and hour) without `,` or `/` characters."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsRequired: true,
		},
		"timezone": {
			Description:  lang.Markdown("What time zone the `start` and `end` times are specified in. Defaults to the local time zone of the Nomad Client the job is scheduled onto."),
			DefaultValue: schema.DefaultValue{Value: cty.StringVal("Local")},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
	},
}
