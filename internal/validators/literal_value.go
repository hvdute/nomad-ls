package custom_validators

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl-lang/validator"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

var _ validator.Validator = (*AllowedValues)(nil)

// AllowedValues reports attribute values which are not part of a LiteralValue
// (enum) constraint.
//
// Only literal values are checked, so an expression such as var.type is never
// reported even when it could evaluate to an invalid value. When the literal
// value also has the wrong type, AttributeType reports it instead, which
// avoids two diagnostics for the same value.
type AllowedValues struct{}

func (v AllowedValues) Visit(ctx context.Context, node hclsyntax.Node, nodeSchema schema.Schema) (context.Context, hcl.Diagnostics) {
	var diags hcl.Diagnostics

	attr, ok := node.(*hclsyntax.Attribute)
	if !ok {
		return ctx, diags
	}

	attrSchema, ok := nodeSchema.(*schema.AttributeSchema)
	if !ok || attrSchema == nil || attrSchema.Constraint == nil {
		return ctx, diags
	}

	// Task drivers are open-ended. A separate rule warns about drivers that
	// are not built in, so do not report them as an invalid enum value here.
	if attr.Name == "driver" {
		return ctx, diags
	}

	if list, ok := listConstraint(attrSchema.Constraint); ok {
		return ctx, listValueDiagnostics(attr, list)
	}

	allowed := constraintValues(attrSchema.Constraint)
	if len(allowed) == 0 {
		return ctx, diags
	}

	val, ok := literalExpressionValue(attr.Expr)
	if !ok {
		return ctx, diags
	}
	if !val.IsWhollyKnown() || val.IsNull() {
		return ctx, diags
	}

	valType := val.Type()
	hasSameType := false
	for _, candidate := range allowed {
		if candidate.Type().Equals(valType) {
			hasSameType = true
			break
		}
	}
	if !hasSameType {
		// Type mismatches are reported by AttributeType.
		return ctx, diags
	}

	for _, candidate := range allowed {
		if candidate.RawEquals(val) {
			return ctx, diags
		}
		if matchesPrefix(candidate, val) {
			return ctx, diags
		}
	}

	rng := attr.Expr.Range()
	diags = append(diags, &hcl.Diagnostic{
		Severity: hcl.DiagError,
		Summary:  "Invalid attribute value",
		Detail: fmt.Sprintf("Incorrect value for attribute %q: %s is not one of %s.",
			attr.Name, formatValue(val), formatValues(allowed)),
		Subject: &rng,
	})

	return ctx, diags
}

// listConstraint returns the list constraint in cons, if any. A OneOf is
// searched because schemas may combine a list with another constraint.
func listConstraint(cons schema.Constraint) (schema.List, bool) {
	switch c := cons.(type) {
	case schema.List:
		return c, true
	case schema.OneOf:
		for _, inner := range c {
			if list, ok := listConstraint(inner); ok {
				return list, true
			}
		}
	}

	return schema.List{}, false
}

// listValueDiagnostics reports list elements which are not part of the
// element's LiteralValue (enum) constraint.
func listValueDiagnostics(attr *hclsyntax.Attribute, list schema.List) hcl.Diagnostics {
	var diags hcl.Diagnostics

	if list.Elem == nil {
		return diags
	}

	allowed := constraintValues(list.Elem)
	if len(allowed) == 0 {
		return diags
	}

	tuple, ok := attr.Expr.(*hclsyntax.TupleConsExpr)
	if !ok {
		return diags
	}

	for _, elemExpr := range tuple.Exprs {
		val, ok := literalExpressionValue(elemExpr)
		if !ok || !val.IsWhollyKnown() || val.IsNull() {
			continue
		}

		valType := val.Type()
		hasSameType := false
		for _, candidate := range allowed {
			if candidate.Type().Equals(valType) {
				hasSameType = true
				break
			}
		}
		if !hasSameType {
			// Type mismatches are reported by AttributeType.
			continue
		}

		valid := false
		for _, candidate := range allowed {
			if candidate.RawEquals(val) || matchesPrefix(candidate, val) {
				valid = true
				break
			}
		}
		if valid {
			continue
		}

		rng := elemExpr.Range()
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  "Invalid attribute value",
			Detail: fmt.Sprintf("Incorrect value for attribute %q: %s is not one of %s.",
				attr.Name, formatValue(val), formatValues(allowed)),
			Subject: &rng,
		})
	}

	return diags
}

// constraintValues collects every LiteralValue accepted by a constraint,
// including values nested inside OneOf.
func constraintValues(cons schema.Constraint) []cty.Value {
	switch c := cons.(type) {
	case nil:
		return nil
	case schema.OneOf:
		var values []cty.Value
		seen := make(map[string]struct{})
		for _, inner := range c {
			for _, value := range constraintValues(inner) {
				key := value.GoString()
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				values = append(values, value)
			}
		}
		return values
	case schema.LiteralValue:
		return []cty.Value{c.Value}
	}

	return nil
}

// literalExpressionValue evaluates an expression only when it is a literal
// value. Anything else, such as a reference, a function call or an operation,
// returns ok == false.
func literalExpressionValue(expr hclsyntax.Expression) (cty.Value, bool) {
	switch e := expr.(type) {
	case *hclsyntax.LiteralValueExpr:
		return e.Val, true
	case *hclsyntax.TemplateExpr:
		if !e.IsStringLiteral() {
			return cty.NilVal, false
		}
	case *hclsyntax.TemplateWrapExpr:
		return literalExpressionValue(e.Wrapped)
	case *hclsyntax.ParenthesesExpr:
		return literalExpressionValue(e.Expression)
	default:
		return cty.NilVal, false
	}

	val, diags := expr.Value(&hcl.EvalContext{})
	if diags.HasErrors() {
		return cty.NilVal, false
	}

	return val, true
}

// matchesPrefix reports whether value is a non-empty extension of a string
// prefix allowed value. A literal value that ends in "/" acts as a prefix
// pattern, which is how open-ended values such as network.mode "cni/<name>"
// are modelled.
func matchesPrefix(allowed, value cty.Value) bool {
	if allowed.Type() != cty.String || value.Type() != cty.String {
		return false
	}

	prefix := allowed.AsString()
	if !strings.HasSuffix(prefix, "/") {
		return false
	}

	got := value.AsString()

	return len(got) > len(prefix) && strings.HasPrefix(got, prefix)
}

// formatValue renders a literal value for a diagnostic message.
func formatValue(value cty.Value) string {
	switch value.Type() {
	case cty.String:
		return fmt.Sprintf("%q", value.AsString())
	case cty.Bool:
		return fmt.Sprintf("%t", value.True())
	case cty.Number:
		return value.AsBigFloat().Text('f', -1)
	default:
		return value.GoString()
	}
}

// formatValues renders the allowed values as a quoted list.
func formatValues(values []cty.Value) string {
	rendered := make([]string, 0, len(values))
	for _, value := range values {
		rendered = append(rendered, formatValue(value))
	}

	switch len(rendered) {
	case 0:
		return "any"
	case 1:
		return rendered[0]
	default:
		return strings.Join(rendered[:len(rendered)-1], ", ") + " or " + rendered[len(rendered)-1]
	}
}
