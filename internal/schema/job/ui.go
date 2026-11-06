package job

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

var UISchema = &schema.BodySchema{
	Attributes: map[string]*schema.AttributeSchema{
		"description": {
			Description:  lang.Markdown("The markdown-enabled description of the job. We support [GitHub Flavored Markdown](https://github.github.com/gfm/)."),
			DefaultValue: schema.DefaultValue{Value: cty.StringVal("")},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		// TODO: change this type
		"link": {
			Description: lang.PlainText("A link that should show up in the header of the job index page in the Web UI. A job can have any number of links, and they must contain both a string `label` and `url`."),
			Body:        LinkSchema,
		},
	},
}

var LinkSchema = &schema.BodySchema{
	Attributes: map[string]*schema.AttributeSchema{
		"label": {
			Description: lang.Markdown("Specifies the text of the link shown in the Web UI."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsRequired: true,
		},
		"url": {
			Description: lang.Markdown("Specifies the URL the link points to in the Web UI."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsRequired: true,
		},
	},
}
