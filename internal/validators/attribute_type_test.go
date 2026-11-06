package custom_validators_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/languages"
	"github.com/loczek/nomad-ls/internal/store"
)

const testFileName = "test.nomad"

// validateJobSource parses a job file, runs the full schema validation
// pipeline and returns the diagnostics for that file.
func validateJobSource(t *testing.T, src string) hcl.Diagnostics {
	t.Helper()

	doc := store.NewDocument(languages.NomadJob)
	_, parseDiags := doc.ParseHCL([]byte(src), testFileName)
	if parseDiags.HasErrors() {
		t.Fatalf("parse failed: %s", parseDiags.Error())
	}

	st := store.NewStore()
	st.AddFile(testFileName, doc)

	dec := decoder.NewDecoder(&st)
	dec.SetContext(decoder.NewDecoderContext())

	pathDec, err := dec.Path(lang.Path{Path: testFileName, LanguageID: languages.NomadJob.String()})
	if err != nil {
		t.Fatal(err)
	}

	if err := doc.UpdateReferences(pathDec, testFileName); err != nil {
		t.Fatal(err)
	}

	diags, err := pathDec.ValidateFile(context.Background(), testFileName)
	if err != nil {
		t.Fatal(err)
	}

	return diags
}

// typeDiagnostics returns the diagnostics reported by the attribute type
// validator.
func typeDiagnostics(diags hcl.Diagnostics) hcl.Diagnostics {
	var matches hcl.Diagnostics
	for _, diag := range diags {
		if diag.Summary == "Incorrect attribute value type" {
			matches = append(matches, diag)
		}
	}

	return matches
}

func requireTypeError(t *testing.T, src, detail string) {
	t.Helper()

	diags := typeDiagnostics(validateJobSource(t, src))
	if len(diags) != 1 {
		t.Fatalf("want one type diagnostic containing %q, got %d in:\n%s", detail, len(diags), diags.Error())
	}
	if !strings.Contains(diags[0].Detail, detail) {
		t.Fatalf("want detail containing %q, got %q", detail, diags[0].Detail)
	}
	if diags[0].Severity != hcl.DiagError {
		t.Fatalf("want error severity, got %v", diags[0].Severity)
	}
	if diags[0].Subject == nil {
		t.Fatal("want diagnostic subject range")
	}
}

func requireNoTypeError(t *testing.T, src string) {
	t.Helper()

	diags := typeDiagnostics(validateJobSource(t, src))
	if len(diags) != 0 {
		t.Fatalf("unexpected type diagnostics:\n%s", diags.Error())
	}
}

func TestAttributeType_AcceptsValidLiterals(t *testing.T) {
	cases := map[string]string{
		"list of strings": `
job "example" {
  datacenters = ["dc1"]
}`,
		"empty list": `
job "example" {
  datacenters = []
}`,
		"number": `
job "example" {
  priority = 50
}`,
		"bool": `
job "example" {
  all_at_once = true
}`,
		"map of strings": `
job "example" {
  meta = {
    owner = "platform"
  }
}`,
		"empty map": `
job "example" {
  meta = {}
}`,
		"arithmetic": `
job "example" {
  priority = 40 + 10
}`,
	}

	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			requireNoTypeError(t, src)
		})
	}
}

func TestAttributeType_RejectsWrongLiteralTypes(t *testing.T) {
	cases := []struct {
		name   string
		src    string
		detail string
	}{
		{
			name: "string where list is required",
			src: `
job "example" {
  datacenters = "dc1"
}`,
			detail: `Incorrect value for attribute "datacenters": list of string required.`,
		},
		{
			name: "list where string is required",
			src: `
job "example" {
  periodic {
    cron = ["x"]
  }
}`,
			detail: `Incorrect value for attribute "cron": string required.`,
		},
		{
			name: "string where number is required",
			src: `
job "example" {
  group "cache" {
    scaling {
      min = "1"
      max = 3
    }
  }
}`,
			detail: `Incorrect value for attribute "min": number required.`,
		},
		{
			name: "number where string is required",
			src: `
job "example" {
  name = 42
}`,
			detail: `Incorrect value for attribute "name": string required.`,
		},
		{
			name: "string where bool is required",
			src: `
job "example" {
  all_at_once = "true"
}`,
			detail: `Incorrect value for attribute "all_at_once": bool required.`,
		},
		{
			name: "list of numbers where list of strings is required",
			src: `
job "example" {
  datacenters = [1]
}`,
			detail: `Incorrect value for attribute "datacenters": list of string required.`,
		},
		{
			name: "number where map of strings is required",
			src: `
job "example" {
  meta = {
    owner = 1
  }
}`,
			detail: `Incorrect value for attribute "meta": map of string required.`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireTypeError(t, tc.src, tc.detail)
		})
	}
}

func TestAttributeType_SkipsDynamicValues(t *testing.T) {
	cases := map[string]string{
		"variable reference": `
job "example" {
  datacenters = var.datacenters
}`,
		"local reference": `
job "example" {
  datacenters = local.datacenters
}`,
		"function call": `
job "example" {
  datacenters = concat(["dc1"], ["dc2"])
}`,
		"interpolated string": `
job "example" {
  name = "${var.name}-suffix"
}`,
		"conditional": `
job "example" {
  priority = var.enabled ? 50 : 10
}`,
		"null": `
job "example" {
  name = null
}`,
	}

	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			requireNoTypeError(t, src)
		})
	}
}

func TestAttributeType_ReportsRange(t *testing.T) {
	src := `job "example" {
  datacenters = "dc1"
}`
	diags := typeDiagnostics(validateJobSource(t, src))
	if len(diags) != 1 {
		t.Fatalf("want one type diagnostic, got %d", len(diags))
	}

	subject := diags[0].Subject
	if subject.Start.Line != 2 || subject.Start.Column != 17 {
		t.Fatalf("unexpected range start: %#v", subject.Start)
	}
}
