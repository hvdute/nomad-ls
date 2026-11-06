package job_test

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/schema/job"
	"github.com/zclconf/go-cty/cty"
)

// bodyCase is one body reachable from the job schema, together with the block
// chain that leads to it.
type bodyCase struct {
	name  string
	chain []blockStep
	body  *schema.BodySchema
}

type blockStep struct {
	name  string
	block *schema.BlockSchema
	body  *schema.BodySchema
}

func collectBodyCases() []bodyCase {
	cases := []bodyCase{{
		name: "job",
		chain: []blockStep{{
			name:  "job",
			block: &schema.BlockSchema{Labels: []*schema.LabelSchema{{Name: "name"}}},
			body:  job.JobSchema,
		}},
		body: job.JobSchema,
	}}

	var walk func(name string, chain []blockStep, body *schema.BodySchema)
	walk = func(name string, chain []blockStep, body *schema.BodySchema) {
		names := make([]string, 0, len(body.Blocks))
		for blockName := range body.Blocks {
			names = append(names, blockName)
		}
		sort.Strings(names)

		for _, blockName := range names {
			block := body.Blocks[blockName]
			if block.Body == nil {
				continue
			}
			nextChain := append(append([]blockStep{}, chain...), blockStep{name: blockName, block: block, body: block.Body})
			cases = append(cases, bodyCase{
				name:  name + "." + blockName,
				chain: nextChain,
				body:  block.Body,
			})
			walk(name+"."+blockName, nextChain, block.Body)
		}
	}

	walk("job", cases[0].chain, job.JobSchema)

	return cases
}

func TestBodyFixtures(t *testing.T) {
	for _, tc := range collectBodyCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("valid", func(t *testing.T) {
				src := renderChain(tc.chain, renderBody(tc.body, len(tc.chain)), 0)
				diags := validateJobSource(t, src)
				if errors := withSeverity(diags, hcl.DiagError); len(errors) != 0 {
					t.Fatalf("unexpected errors: %s", errors.Error())
				}
			})

			t.Run("invalid", func(t *testing.T) {
				src := renderChain(tc.chain, renderBody(tc.body, len(tc.chain))+indent(len(tc.chain))+"not_a_real_block {\n"+indent(len(tc.chain))+"}\n", 0)
				diags := validateJobSource(t, src)
				requireDiagnostic(t, diags, hcl.DiagError, "Unexpected block", `Blocks of type "not_a_real_block" are not expected here`)
			})

			t.Run("completion", func(t *testing.T) {
				if tc.body.AnyAttribute != nil || (len(tc.body.Attributes) == 0 && len(tc.body.Blocks) == 0) {
					t.Skip("body has no named attributes or blocks")
				}

				chain := append([]blockStep{}, tc.chain...)
				chain[len(chain)-1].body = &schema.BodySchema{}

				src := renderChain(chain, cursorMarker+"\n", 0)
				candidates := completionAtCursor(t, src)

				var want []string
				for name := range tc.body.Attributes {
					want = append(want, name)
				}
				for name := range tc.body.Blocks {
					want = append(want, name)
				}
				sort.Strings(want)

				for _, name := range want {
					requireCandidate(t, candidates, name)
				}
			})
		})
	}
}

// renderChain renders the block chain with the required content of every
// body on the way and appends extra to the innermost body.
func renderChain(chain []blockStep, extra string, depth int) string {
	step := chain[0]

	if len(chain) == 1 {
		return renderBlock(step, extra, depth)
	}

	// The required blocks of this body already include the block rendered by
	// the rest of the chain, so skip it here to avoid a duplicate.
	content := renderBodyExcept(step.body, depth+1, chain[1].name) + renderChain(chain[1:], extra, depth+1)

	return renderBlock(step, content, depth)
}

func renderBlock(step blockStep, content string, depth int) string {
	var labels string
	for range step.block.Labels {
		labels += ` "example"`
	}

	return indent(depth) + step.name + labels + " {\n" +
		content +
		indent(depth) + "}\n"
}

func renderBody(body *schema.BodySchema, depth int) string {
	return renderBodyExcept(body, depth, "")
}

// renderBodyExcept renders the required content of a body, skipping the named
// block because the caller renders it separately.
func renderBodyExcept(body *schema.BodySchema, depth int, skipBlock string) string {
	var out strings.Builder

	names := make([]string, 0, len(body.Attributes))
	for name := range body.Attributes {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		attribute := body.Attributes[name]
		if !attribute.IsRequired {
			continue
		}
		out.WriteString(indent(depth) + name + " = " + sampleValue(attribute.Constraint) + "\n")
	}

	blockNames := make([]string, 0, len(body.Blocks))
	for name := range body.Blocks {
		blockNames = append(blockNames, name)
	}
	sort.Strings(blockNames)

	for _, name := range blockNames {
		block := body.Blocks[name]
		if name == skipBlock {
			continue
		}
		if block.MinItems == 0 || block.Body == nil || depth > 10 {
			continue
		}
		out.WriteString(renderBlock(blockStep{name: name, block: block}, renderBody(block.Body, depth+1), depth))
	}

	// Some bodies need an optional attribute to satisfy cross-field rules.
	switch body {
	case job.CheckSchema:
		out.WriteString(indent(depth) + `port = "http"` + "\n")
	case job.TemplateSchema:
		out.WriteString(indent(depth) + `source = "example.tpl"` + "\n")
	}

	return out.String()
}

func sampleValue(constraint schema.Constraint) string {
	switch c := constraint.(type) {
	case schema.LiteralValue:
		return renderCtyValue(c.Value)
	case schema.LiteralType:
		return sampleForType(c.Type)
	case schema.AnyExpression:
		return sampleForType(c.OfType)
	case schema.TypeDeclaration:
		return "string"
	case schema.OneOf:
		for _, inner := range c {
			if literal, ok := inner.(schema.LiteralValue); ok {
				return renderCtyValue(literal.Value)
			}
		}
		for _, inner := range c {
			if literalType, ok := inner.(schema.LiteralType); ok {
				return sampleForType(literalType.Type)
			}
		}
		for _, inner := range c {
			if expression, ok := inner.(schema.AnyExpression); ok {
				return sampleForType(expression.OfType)
			}
		}
	}

	return "null"
}

func sampleForType(typ cty.Type) string {
	switch {
	case typ.Equals(cty.String):
		return `"example"`
	case typ.Equals(cty.Number):
		return "1"
	case typ.Equals(cty.Bool):
		return "true"
	case typ.IsListType(), typ.IsSetType(), typ.IsTupleType():
		return "[]"
	case typ.IsMapType(), typ.IsObjectType():
		return "{}"
	default:
		return `"example"`
	}
}

func renderCtyValue(value cty.Value) string {
	switch value.Type() {
	case cty.String:
		return fmt.Sprintf("%q", value.AsString())
	case cty.Number:
		return value.AsBigFloat().Text('f', -1)
	case cty.Bool:
		return fmt.Sprintf("%t", value.True())
	default:
		return "null"
	}
}

func indent(depth int) string {
	return strings.Repeat("  ", depth)
}
