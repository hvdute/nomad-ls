package custom_validators

import (
	"context"
	"fmt"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl-lang/validator"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

var _ validator.Validator = (*AttributeType)(nil)

// AttributeType reports attribute values whose type does not match the type
// declared by the schema constraint.
//
// Only values which can be evaluated statically are checked. References,
// function calls, unknown values and null are skipped so that the validator
// never reports a false positive for an expression that can only be resolved
// at runtime.
type AttributeType struct{}

func (v AttributeType) Visit(ctx context.Context, node hclsyntax.Node, nodeSchema schema.Schema) (context.Context, hcl.Diagnostics) {
	var diags hcl.Diagnostics

	attr, ok := node.(*hclsyntax.Attribute)
	if !ok {
		return ctx, diags
	}

	attrSchema, ok := nodeSchema.(*schema.AttributeSchema)
	if !ok || attrSchema == nil || attrSchema.Constraint == nil {
		return ctx, diags
	}

	expected := constraintTypes(attrSchema.Constraint)
	if len(expected) == 0 {
		return ctx, diags
	}

	val, valDiags := attr.Expr.Value(&hcl.EvalContext{})
	if valDiags.HasErrors() {
		// The expression cannot be evaluated statically, for example because
		// it references variables or calls a function.
		return ctx, diags
	}
	if !val.IsWhollyKnown() || val.IsNull() {
		return ctx, diags
	}

	got := val.Type()
	if got == cty.DynamicPseudoType {
		return ctx, diags
	}

	for _, want := range expected {
		if typeAssignable(got, want) {
			return ctx, diags
		}
	}

	rng := attr.Expr.Range()
	diags = append(diags, &hcl.Diagnostic{
		Severity: hcl.DiagError,
		Summary:  "Incorrect attribute value type",
		Detail: fmt.Sprintf("Incorrect value for attribute %q: %s required.",
			attr.Name, typeList(expected)),
		Subject: &rng,
	})

	return ctx, diags
}

// constraintTypes returns the type(s) accepted by a constraint. A OneOf may
// accept more than one type, in which case every entry is returned.
func constraintTypes(cons schema.Constraint) []cty.Type {
	switch c := cons.(type) {
	case nil:
		return nil
	case schema.OneOf:
		var types []cty.Type
		for _, inner := range c {
			types = append(types, constraintTypes(inner)...)
		}
		return types
	case schema.LiteralType:
		return validType(c.Type)
	case schema.LiteralValue:
		return validType(c.Value.Type())
	case schema.AnyExpression:
		return validType(c.OfType)
	case schema.Reference:
		return validType(c.OfType)
	}

	if typeAware, ok := cons.(schema.TypeAwareConstraint); ok {
		if typ, ok := typeAware.ConstraintType(); ok {
			return validType(typ)
		}
	}

	return nil
}

func validType(typ cty.Type) []cty.Type {
	if typ == cty.NilType {
		return nil
	}

	return []cty.Type{typ}
}

// typeAssignable reports whether a value of type got can be assigned to an
// attribute of type want.
//
// Primitive types must match exactly, so "1" is not assignable to a number and
// 1 is not assignable to a string. Collections are matched structurally, which
// lets a tuple literal such as ["dc1"] satisfy a list of strings constraint.
func typeAssignable(got, want cty.Type) bool {
	if want == cty.DynamicPseudoType || got == cty.DynamicPseudoType {
		return true
	}
	if got.Equals(want) {
		return true
	}

	switch {
	case want.IsListType(), want.IsSetType():
		elem := want.ElementType()
		switch {
		case got.IsListType(), got.IsSetType():
			return typeAssignable(got.ElementType(), elem)
		case got.IsTupleType():
			for _, elemType := range got.TupleElementTypes() {
				if !typeAssignable(elemType, elem) {
					return false
				}
			}
			return true
		}
		return false

	case want.IsMapType():
		elem := want.ElementType()
		switch {
		case got.IsMapType():
			return typeAssignable(got.ElementType(), elem)
		case got.IsObjectType():
			for _, elemType := range got.AttributeTypes() {
				if !typeAssignable(elemType, elem) {
					return false
				}
			}
			return true
		}
		return false

	case want.IsTupleType():
		if !got.IsTupleType() {
			return false
		}
		gotElems := got.TupleElementTypes()
		wantElems := want.TupleElementTypes()
		if len(gotElems) != len(wantElems) {
			return false
		}
		for i := range wantElems {
			if !typeAssignable(gotElems[i], wantElems[i]) {
				return false
			}
		}
		return true

	case want.IsObjectType():
		if !got.IsObjectType() {
			return false
		}
		// Missing attributes are reported by MissingRequiredAttribute, not
		// here. Only attributes that are present are checked.
		gotAttrs := got.AttributeTypes()
		for name, wantType := range want.AttributeTypes() {
			gotType, ok := gotAttrs[name]
			if !ok {
				continue
			}
			if !typeAssignable(gotType, wantType) {
				return false
			}
		}
		return true
	}

	return false
}

// typeList renders the expected types for a diagnostic message, for example
// "string" or "list of string or reference".
func typeList(types []cty.Type) string {
	names := make([]string, 0, len(types))
	seen := make(map[string]struct{}, len(types))

	for _, typ := range types {
		if typ == cty.NilType {
			continue
		}
		name := typ.FriendlyName()
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}

	switch len(names) {
	case 0:
		return "no value"
	case 1:
		return names[0]
	default:
		return joinWithOr(names)
	}
}

func joinWithOr(names []string) string {
	if len(names) == 0 {
		return ""
	}
	if len(names) == 1 {
		return names[0]
	}

	out := names[0]
	for _, name := range names[1 : len(names)-1] {
		out += ", " + name
	}

	return out + " or " + names[len(names)-1]
}
