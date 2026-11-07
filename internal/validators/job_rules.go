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

var _ validator.Validator = (*JobRules)(nil)

// JobRules reports cross-field and semantic mistakes that the per-node
// schema validators cannot express, such as mutually exclusive attributes or
// field combinations that depend on another field's value.
//
// Only literal values are used to decide a rule. When a rule depends on an
// expression that cannot be evaluated statically the rule is skipped, so a
// conditional value never produces a false positive.
type JobRules struct{}

func (v JobRules) Visit(ctx context.Context, node hclsyntax.Node, nodeSchema schema.Schema) (context.Context, hcl.Diagnostics) {
	switch n := node.(type) {
	case *hclsyntax.Body:
		return ctx, validateUniqueBlockLabels(n)
	case *hclsyntax.Block:
		return ctx, validateBlockRules(n)
	}

	return ctx, nil
}

func validateBlockRules(block *hclsyntax.Block) hcl.Diagnostics {
	switch block.Type {
	case "job":
		return validateJobBlock(block)
	case "template":
		return validateTemplateBlock(block)
	case "volume":
		return validateVolumeBlock(block)
	case "disconnect":
		return validateDisconnectBlock(block)
	case "resources":
		return validateResourcesBlock(block)
	case "service":
		return validateServiceChecks(block)
	case "task":
		return validateTaskDriver(block)
	}

	return nil
}

// builtInDrivers are the task drivers that ship with Nomad. Third-party
// drivers are accepted by Nomad, so an unknown name is only a warning and its
// config block is left unvalidated.
var builtInDrivers = []string{"docker", "exec", "java", "qemu", "raw_exec"}

func validateTaskDriver(block *hclsyntax.Block) hcl.Diagnostics {
	attr, ok := block.Body.Attributes["driver"]
	if !ok {
		return nil
	}

	driver, ok := literalString(block.Body, "driver")
	if !ok {
		return nil
	}

	for _, builtIn := range builtInDrivers {
		if driver == builtIn {
			return nil
		}
	}

	rng := attr.Expr.Range()

	return hcl.Diagnostics{&hcl.Diagnostic{
		Severity: hcl.DiagWarning,
		Summary:  fmt.Sprintf("Unknown task driver %q", driver),
		Detail: fmt.Sprintf("%q is not a built-in Nomad task driver. The driver configuration is not validated. Built-in drivers are %s.",
			driver, joinQuoted(builtInDrivers)),
		Subject: &rng,
	}}
}

func joinQuoted(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, fmt.Sprintf("%q", value))
	}

	return strings.Join(quoted, ", ")
}

// validateJobBlock implements rules which need the job scheduler type.
func validateJobBlock(block *hclsyntax.Block) hcl.Diagnostics {
	var diags hcl.Diagnostics

	jobType := "service"
	if _, ok := block.Body.Attributes["type"]; ok {
		value, ok := literalString(block.Body, "type")
		if !ok {
			// The scheduler type is dynamic, so the rule cannot be decided.
			return nil
		}
		jobType = value
	}

	if jobType == "batch" || jobType == "sysbatch" {
		return nil
	}

	for _, groupBlock := range block.Body.Blocks {
		if groupBlock.Type != "group" {
			continue
		}

		attr, ok := groupBlock.Body.Attributes["max_run_duration"]
		if !ok {
			continue
		}

		diags = append(diags, newDiagnostic(
			"Invalid \"group\" block",
			fmt.Sprintf("`max_run_duration` is only valid for `batch` and `sysbatch` jobs, but this job has type %q.", jobType),
			attr.SrcRange,
		))
	}

	return diags
}

func validateTemplateBlock(block *hclsyntax.Block) hcl.Diagnostics {
	var diags hcl.Diagnostics

	dataAttr, hasData := block.Body.Attributes["data"]
	_, hasSource := block.Body.Attributes["source"]

	switch {
	case hasSource && hasData:
		diags = append(diags, newDiagnostic(
			"Invalid \"template\" block",
			"A template block must set exactly one of `source` or `data`, not both.",
			dataAttr.SrcRange,
		))
	case !hasSource && !hasData:
		diags = append(diags, newDiagnostic(
			"Invalid \"template\" block",
			"A template block must set one of `source` or `data`.",
			block.TypeRange,
		))
	}

	changeMode, ok := literalString(block.Body, "change_mode")
	if !ok || changeMode != "script" {
		return diags
	}

	changeScript, ok := singleBlock(block.Body, "change_script")
	if !ok {
		return diags
	}
	if _, ok := changeScript.Body.Attributes["command"]; !ok {
		attr := block.Body.Attributes["change_mode"]
		diags = append(diags, newDiagnostic(
			"Invalid \"template\" block",
			"`change_mode = \"script\"` requires a `change_script` block with a `command` attribute.",
			attr.SrcRange,
		))
	}

	return diags
}

func validateVolumeBlock(block *hclsyntax.Block) hcl.Diagnostics {
	var diags hcl.Diagnostics

	perAlloc, perAllocSet := literalBool(block.Body, "per_alloc")
	sticky, stickySet := literalBool(block.Body, "sticky")
	if perAlloc && perAllocSet && sticky && stickySet {
		attr := block.Body.Attributes["sticky"]
		diags = append(diags, newDiagnostic(
			"Invalid \"volume\" block",
			"`per_alloc` and `sticky` cannot both be true.",
			attr.SrcRange,
		))
	}

	volumeType, ok := literalString(block.Body, "type")
	if !ok {
		return diags
	}

	csiOnly := []string{"access_mode", "attachment_mode"}
	switch volumeType {
	case "csi":
		for _, name := range csiOnly {
			if _, ok := block.Body.Attributes[name]; ok {
				continue
			}
			diags = append(diags, newDiagnostic(
				"Invalid \"volume\" block",
				fmt.Sprintf("A CSI volume requires the %q attribute.", name),
				block.TypeRange,
			))
		}
	case "host":
		// Nomad accepts access_mode on host volumes: VolumeRequest.Validate
		// switches on it for VolumeTypeHost and only rejects the CSI-only
		// modes. attachment_mode is not checked for host volumes at all, so
		// neither attribute is reported as misplaced here.
		diags = append(diags, validateHostVolumeAccessMode(block)...)
	}

	return diags
}

// hostVolumeAccessModes are the access modes VolumeRequest.Validate accepts for
// host volumes. Nomad defaults them from read_only, so an empty value is fine.
var hostVolumeAccessModes = map[string]bool{
	"":                          true,
	"single-node-reader-only":   true,
	"single-node-writer":        true,
	"single-node-single-writer": true,
	"single-node-multi-writer":  true,
}

func validateHostVolumeAccessMode(block *hclsyntax.Block) hcl.Diagnostics {
	attr, ok := block.Body.Attributes["access_mode"]
	if !ok {
		return nil
	}

	mode, ok := literalString(block.Body, "access_mode")
	if !ok {
		return nil
	}

	if !hostVolumeAccessModes[mode] {
		return append(hcl.Diagnostics{}, newDiagnostic(
			"Invalid \"volume\" block",
			fmt.Sprintf("%q is a CSI-only access mode; host volumes cannot be mounted with it.", mode),
			attr.SrcRange,
		))
	}

	if mode != "single-node-reader-only" {
		return nil
	}

	// Nomad requires read_only for single-node-reader-only. Skip the check when
	// read_only is an expression that cannot be resolved statically; an absent
	// attribute means the default, false.
	readOnlyAttr, hasReadOnly := block.Body.Attributes["read_only"]
	if hasReadOnly {
		if readOnly, literal := literalBool(block.Body, "read_only"); !literal || readOnly {
			return nil
		}
	}

	target := attr.SrcRange
	if hasReadOnly {
		target = readOnlyAttr.SrcRange
	}

	return append(hcl.Diagnostics{}, newDiagnostic(
		"Invalid \"volume\" block",
		"`access_mode = \"single-node-reader-only\"` requires `read_only = true` for host volumes.",
		target,
	))
}

func validateDisconnectBlock(block *hclsyntax.Block) hcl.Diagnostics {
	_, hasLostAfter := block.Body.Attributes["lost_after"]
	stopAfter, hasStopAfter := block.Body.Attributes["stop_on_client_after"]
	if !hasLostAfter || !hasStopAfter {
		return nil
	}

	return append(hcl.Diagnostics{}, newDiagnostic(
		"Invalid \"disconnect\" block",
		"`lost_after` and `stop_on_client_after` cannot be set in the same disconnect block.",
		stopAfter.SrcRange,
	))
}

func validateResourcesBlock(block *hclsyntax.Block) hcl.Diagnostics {
	_, hasCPU := block.Body.Attributes["cpu"]
	cores, hasCores := block.Body.Attributes["cores"]
	if !hasCPU || !hasCores {
		return nil
	}

	return append(hcl.Diagnostics{}, newDiagnostic(
		"Invalid \"resources\" block",
		"`cpu` and `cores` cannot be set in the same resources block.",
		cores.SrcRange,
	))
}

func validateServiceChecks(block *hclsyntax.Block) hcl.Diagnostics {
	var diags hcl.Diagnostics

	_, hasServicePort := block.Body.Attributes["port"]

	for _, checkBlock := range block.Body.Blocks {
		if checkBlock.Type != "check" {
			continue
		}

		checkType, ok := literalString(checkBlock.Body, "type")
		if !ok {
			continue
		}

		_, hasPath := checkBlock.Body.Attributes["path"]
		_, hasCommand := checkBlock.Body.Attributes["command"]
		_, hasPort := checkBlock.Body.Attributes["port"]

		switch checkType {
		case "http":
			if !hasPath {
				diags = append(diags, newDiagnostic(
					"Invalid \"check\" block",
					"An HTTP check requires a `path` attribute.",
					checkBlock.TypeRange,
				))
			}
			if !hasPort && !hasServicePort {
				diags = append(diags, newDiagnostic(
					"Invalid \"check\" block",
					"An HTTP check requires a `port`, either on the check or on the service.",
					checkBlock.TypeRange,
				))
			}
		case "tcp", "grpc":
			if !hasPort && !hasServicePort {
				diags = append(diags, newDiagnostic(
					"Invalid \"check\" block",
					fmt.Sprintf("A %q check requires a `port`, either on the check or on the service.", checkType),
					checkBlock.TypeRange,
				))
			}
		case "script":
			if !hasCommand {
				diags = append(diags, newDiagnostic(
					"Invalid \"check\" block",
					"A script check requires a `command` attribute.",
					checkBlock.TypeRange,
				))
			}
		}

		expose, ok := literalBool(checkBlock.Body, "expose")
		if !ok || !expose {
			continue
		}

		exposeAttr := checkBlock.Body.Attributes["expose"]
		if checkType != "http" && checkType != "grpc" {
			diags = append(diags, newDiagnostic(
				"Invalid \"check\" block",
				fmt.Sprintf("`expose` requires an `http` or `grpc` check, but this check has type %q.", checkType),
				exposeAttr.SrcRange,
			))
		}
		if _, ok := checkBlock.Body.Attributes["name"]; !ok {
			diags = append(diags, newDiagnostic(
				"Invalid \"check\" block",
				"`expose` requires the check to have a `name`.",
				exposeAttr.SrcRange,
			))
		}
	}

	return diags
}

// uniqueLabelBlockTypes lists the block types whose labels must be unique
// among siblings.
var uniqueLabelBlockTypes = map[string]struct{}{
	"group":  {},
	"task":   {},
	"volume": {},
}

func validateUniqueBlockLabels(body *hclsyntax.Body) hcl.Diagnostics {
	var diags hcl.Diagnostics

	seen := make(map[string]map[string]struct{})

	for _, block := range body.Blocks {
		if _, ok := uniqueLabelBlockTypes[block.Type]; !ok {
			continue
		}
		if len(block.Labels) == 0 {
			continue
		}

		label := block.Labels[0]
		labels, ok := seen[block.Type]
		if !ok {
			labels = make(map[string]struct{})
			seen[block.Type] = labels
		}

		if _, ok := labels[label]; ok {
			lblRange := block.TypeRange
			if len(block.LabelRanges) > 0 {
				lblRange = block.LabelRanges[0]
			}
			diags = append(diags, newDiagnostic(
				"Duplicate block label",
				fmt.Sprintf("Two %q blocks are named %q; block labels must be unique.", block.Type, label),
				lblRange,
			))
			continue
		}

		labels[label] = struct{}{}
	}

	return diags
}

// literalString returns the value of an attribute when it is a string literal.
func literalString(body *hclsyntax.Body, name string) (string, bool) {
	attr, ok := body.Attributes[name]
	if !ok {
		return "", false
	}

	value, ok := literalExpressionValue(attr.Expr)
	if !ok || value.Type() != cty.String || value.IsNull() {
		return "", false
	}

	return value.AsString(), true
}

// literalBool returns the value of an attribute when it is a bool literal.
func literalBool(body *hclsyntax.Body, name string) (bool, bool) {
	attr, ok := body.Attributes[name]
	if !ok {
		return false, false
	}

	value, ok := literalExpressionValue(attr.Expr)
	if !ok || value.Type() != cty.Bool || value.IsNull() {
		return false, false
	}

	return value.True(), true
}

// singleBlock returns the only block of the given type in a body.
func singleBlock(body *hclsyntax.Body, blockType string) (*hclsyntax.Block, bool) {
	var found *hclsyntax.Block
	for _, block := range body.Blocks {
		if block.Type != blockType {
			continue
		}
		if found != nil {
			return nil, false
		}
		found = block
	}

	return found, found != nil
}

func newDiagnostic(summary, detail string, subject hcl.Range) *hcl.Diagnostic {
	return &hcl.Diagnostic{
		Severity: hcl.DiagError,
		Summary:  summary,
		Detail:   detail,
		Subject:  &subject,
	}
}
