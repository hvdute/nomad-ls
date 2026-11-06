package references

import (
	"fmt"
	"strings"

	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/reference"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/loczek/nomad-ls/internal/scope"
	"github.com/zclconf/go-cty/cty"
)

// CommonBuiltinReferences returns the references that Nomad makes available to
// every job. Node attributes and node metadata are client-specific, so only
// the documented, always-present values are listed.
func CommonBuiltinReferences() reference.Targets {
	targets := reference.Targets{
		builtinReference("node.unique.id",
			lang.Markdown("36 character unique client identifier\n\n**Example**: `9afa5da1-8f39-25a2-48dc-ba31fd7c0023`")),
		builtinReference("node.unique.name",
			lang.Markdown("Client's name\n\n**Example**: `nomad-client-10-1-2-4`")),
		builtinReference("node.unique.hostname",
			lang.Markdown("Client's hostname\n\n**Example**: `nomad-client-10-1-2-4`")),
		builtinReference("node.region",
			lang.Markdown("Client's region\n\n**Example**: `global`")),
		builtinReference("node.datacenter",
			lang.Markdown("Client's datacenter\n\n**Example**: `dc1`")),
		builtinReference("node.class",
			lang.Markdown("Client's class\n\n**Example**: `linux-64bit`")),
		builtinReference("node.pool",
			lang.Markdown("Client's node pool\n\n**Example**: `prod`")),
		metaReference(),
	}

	for _, attr := range []struct {
		name    string
		example string
	}{
		{"attr.cpu.arch", "amd64"},
		{"attr.cpu.numcores", "1"},
		{"attr.cpu.totalcompute", "1000"},
		{"attr.os.name", "ubuntu"},
		{"attr.os.version", "20.04"},
		{"attr.kernel.name", "linux"},
		{"attr.kernel.version", "5.15.0"},
		{"attr.nomad.version", "1.9.0"},
		{"attr.nomad.revision", "a1b2c3d4"},
		{"attr.consul.version", "1.17.0"},
		{"attr.vault.version", "1.15.0"},
		{"attr.driver.docker", "1"},
		{"attr.driver.exec", "1"},
		{"attr.driver.java", "1"},
		{"attr.driver.qemu", "1"},
		{"attr.driver.raw_exec", "1"},
		{"attr.unique.hostname", "nomad-client-10-1-2-4"},
		{"attr.unique.network.ip-address", "10.1.2.4"},
	} {
		targets = append(targets, builtinReference(attr.name,
			lang.Markdown(fmt.Sprintf("Node attribute `%s`\n\n**Example**: `%s`", attr.name, attr.example))))
	}

	for _, env := range []struct {
		name    string
		detail  string
		example string
	}{
		{"NOMAD_ALLOC_DIR", "Path to the shared allocation directory", "/alloc"},
		{"NOMAD_TASK_DIR", "Path to the task directory", "/local"},
		{"NOMAD_SECRETS_DIR", "Path to the secrets directory", "/secrets"},
		{"NOMAD_MEMORY_LIMIT", "Memory limit of the task in MB", "256"},
		{"NOMAD_CPU_LIMIT", "CPU limit of the task in MHz", "500"},
		{"NOMAD_ALLOC_ID", "Allocation ID", "9afa5da1-8f39-25a2-48dc-ba31fd7c0023"},
		{"NOMAD_SHORT_ALLOC_ID", "First eight characters of the allocation ID", "9afa5da1"},
		{"NOMAD_ALLOC_NAME", "Allocation name", "example.cache[0]"},
		{"NOMAD_ALLOC_INDEX", "Allocation index", "0"},
		{"NOMAD_TASK_NAME", "Task name", "redis"},
		{"NOMAD_GROUP_NAME", "Group name", "cache"},
		{"NOMAD_JOB_NAME", "Job name", "example"},
		{"NOMAD_NAMESPACE", "Namespace of the job", "default"},
		{"NOMAD_REGION", "Region of the job", "global"},
		{"NOMAD_DC", "Datacenter of the allocation", "dc1"},
	} {
		targets = append(targets, builtinReference(env.name,
			lang.Markdown(fmt.Sprintf("Runtime environment variable: %s\n\n**Example**: `%s`", env.detail, env.example))))
	}

	// Dynamic port variables (NOMAD_IP_<label>, NOMAD_PORT_<label>,
	// NOMAD_ADDR_<label> and friends) depend on the port labels of the job, so
	// they cannot be enumerated here. Use the matching network block to see
	// the labels.

	return targets
}

// FileReferences returns targets which are declared in the file itself and are
// not covered by the schema. Metadata keys are currently the only such values.
func FileReferences(file *hcl.File) reference.Targets {
	if file == nil {
		return nil
	}

	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil
	}

	targets := make(reference.Targets, 0)
	seen := make(map[string]struct{})
	collectMetaTargets(body, &targets, seen)

	return targets
}

func collectMetaTargets(body *hclsyntax.Body, targets *reference.Targets, seen map[string]struct{}) {
	for _, block := range body.Blocks {
		if block.Body != nil {
			collectMetaTargets(block.Body, targets, seen)
		}
	}

	if attr, ok := body.Attributes["meta"]; ok {
		if object, ok := attr.Expr.(*hclsyntax.ObjectConsExpr); ok {
			for _, item := range object.Items {
				key, ok := objectKey(item.KeyExpr)
				if !ok {
					continue
				}
				addMetaTarget(targets, seen, key)
			}
		}
	}

	for _, block := range body.Blocks {
		if block.Type != "meta" || block.Body == nil {
			continue
		}
		for name := range block.Body.Attributes {
			addMetaTarget(targets, seen, name)
		}
	}
}

func addMetaTarget(targets *reference.Targets, seen map[string]struct{}, key string) {
	addr := "meta." + key
	if _, ok := seen[addr]; ok {
		return
	}
	seen[addr] = struct{}{}

	*targets = append(*targets, reference.Target{
		Addr: lang.Address{
			lang.RootStep{Name: "meta"},
			lang.AttrStep{Name: key},
		},
		ScopeId:     scope.MetaScope,
		Type:        cty.String,
		Description: lang.Markdown(fmt.Sprintf("Metadata key %q declared in this file", key)),
	})
}

func objectKey(expr hclsyntax.Expression) (string, bool) {
	value, diags := expr.Value(&hcl.EvalContext{})
	if diags.HasErrors() || value.IsNull() || value.Type() != cty.String {
		return "", false
	}

	return value.AsString(), true
}

func metaReference() reference.Target {
	return reference.Target{
		Addr:        lang.Address{lang.RootStep{Name: "meta"}},
		ScopeId:     scope.MetaScope,
		Type:        cty.DynamicPseudoType,
		Description: lang.Markdown("Client node metadata. Available keys depend on the metadata configured on the client; keys declared in this file are also offered."),
	}
}

func builtinReference(name string, description lang.MarkupContent) reference.Target {
	parts := strings.Split(name, ".")

	addr := make(lang.Address, 0, len(parts))
	addr = append(addr, lang.RootStep{Name: parts[0]})
	for _, part := range parts[1:] {
		addr = append(addr, lang.AttrStep{Name: part})
	}

	return reference.Target{
		Addr:        addr,
		ScopeId:     scope.BuiltinScope,
		Type:        cty.String,
		Description: description,
	}
}
