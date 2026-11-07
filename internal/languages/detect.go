package languages

import (
	"bytes"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// suffixLanguages lists the file suffixes nomad-ls understands. Longer
// suffixes come first so that ".nomad.json" is not matched as ".json" and
// ".vars.hcl" is not matched as a plain HCL file.
var suffixLanguages = []struct {
	suffix string
	lang   LanguageID
}{
	{".nomad.json", NomadJob},
	{".nomad.hcl", NomadJob},
	{".nomad.var", NomadVariable},
	{".nomad.vars", NomadJobVars},
	{".nomad.acl", NomadACL},
	{".nomad.agent", NomadAgent},
	{".nomad.csi", NomadCSIVolume},
	{".nomad.dyn", NomadDynamicHostVolume},
	{".nomad.ns", NomadNapespace},
	{".nomad.np", NomadNodePool},
	{".nomad.rq", NomadResourceQuota},
	{".vars.hcl", NomadJobVars},
	{".nomad", NomadJob},
	{".json", NomadJob},
}

// Detect returns the document kind for a file. The detection applies the
// following precedence:
//
//  1. the language identifier announced by the client,
//  2. the file suffix,
//  3. the document content.
//
// When none of them identifies a supported Nomad document kind, Detect
// returns an error wrapping ErrUnsupportedFileKind. There is deliberately no
// fallback to the job schema: a non-job file must not receive job
// diagnostics.
func Detect(languageID, filename string, content []byte) (LanguageID, error) {
	if lang, ok := FromString(languageID); ok {
		return lang, nil
	}
	if lang, ok := DetectFromSuffix(filename); ok {
		return lang, nil
	}
	if lang, ok := DetectFromContent(content); ok {
		return lang, nil
	}

	return "", &UnsupportedFileError{
		Filename:   filename,
		LanguageID: languageID,
	}
}

// DetectFromSuffix maps a file name to a document kind. The comparison is
// case-insensitive and only looks at the base name.
func DetectFromSuffix(filename string) (LanguageID, bool) {
	if filename == "" {
		return "", false
	}

	base := strings.ToLower(filepath.Base(filename))
	for _, candidate := range suffixLanguages {
		if strings.HasSuffix(base, candidate.suffix) {
			return candidate.lang, true
		}
	}

	return "", false
}

// DetectFromContent inspects the top-level attributes and blocks of an HCL
// document and returns the document kind they describe. It is a best-effort
// fallback for files whose name carries no useful suffix, such as agent.hcl.
func DetectFromContent(content []byte) (LanguageID, bool) {
	body := parseBody(content)
	if body == nil {
		return "", false
	}

	// Nomad Variables are flat files with an optional `path` and an `items`
	// block. Check them first: they are the only job-adjacent kind that uses
	// those names.
	if hasAttribute(body, "path") && (hasAttribute(body, "items") || hasBlock(body, "items")) {
		return NomadVariable, true
	}

	// Volume specifications are identified by their type.
	if volumeType, ok := stringAttribute(body, "type"); ok {
		switch volumeType {
		case "csi":
			return NomadCSIVolume, true
		case "host":
			return NomadDynamicHostVolume, true
		}
	}

	// Resource quotas use a `limit` block (with a nested `region_limit`) or a
	// namespace quota block that only contains `region_limit`.
	if isResourceQuota(body) {
		return NomadResourceQuota, true
	}

	// Job specifications always contain at least one top-level job, variable,
	// locals, or variables block.
	if hasAttribute(body, "job") || hasBlock(body, "job") ||
		hasBlock(body, "variable") || hasBlock(body, "locals") || hasBlock(body, "variables") {
		return NomadJob, true
	}

	if hasBlock(body, "node_pool") {
		return NomadNodePool, true
	}

	if namespace, ok := firstBlock(body, "namespace"); ok {
		// ACL policies grant capabilities inside namespace blocks.
		if hasAttribute(namespace.Body, "policy") || hasAttribute(namespace.Body, "capabilities") {
			return NomadACL, true
		}
		if hasAttribute(namespace.Body, "name") || hasAttribute(body, "name") {
			return NomadNapespace, true
		}
	}

	// A namespace specification is a flat object with a required name and
	// optional namespace-only fields.
	if isNamespace(body) {
		return NomadNapespace, true
	}

	// Agent configuration is the only kind with these root fields.
	if hasAttribute(body, "data_dir") || hasAttribute(body, "bind_addr") ||
		hasBlock(body, "client") || hasBlock(body, "server") {
		return NomadAgent, true
	}

	// A .hcl file with only flat assignments is a job variable file passed to
	// -var-file. Job specs always have a job, variable, locals, or variables
	// block, so they cannot reach this branch.
	if isJobVarsBody(body) {
		return NomadJobVars, true
	}

	return "", false
}

// isJobVarsBody reports whether the body looks like a flat job variable file:
// it has at least one attribute and no blocks.
func isJobVarsBody(body *hclsyntax.Body) bool {
	return len(body.Attributes) > 0 && len(body.Blocks) == 0
}

// parseBody parses an HCL document and returns its top-level body. It returns
// nil when the content is empty or cannot be parsed into a body at all. A
// partial body from an invalid document is used, which keeps detection
// working while the user is typing.
func parseBody(content []byte) *hclsyntax.Body {
	if len(bytes.TrimSpace(content)) == 0 {
		return nil
	}

	file, _ := hclsyntax.ParseConfig(content, "detect.hcl", hcl.InitialPos)
	if file == nil {
		return nil
	}

	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil
	}

	return body
}

func isResourceQuota(body *hclsyntax.Body) bool {
	if hasAttribute(body, "limit") || hasBlock(body, "limit") {
		return true
	}

	// A namespace quota wraps the limit in a namespace block.
	for _, block := range body.Blocks {
		if hasAttribute(block.Body, "region_limit") || hasBlock(block.Body, "region_limit") {
			return true
		}
	}

	return false
}

var namespaceBlocks = []string{
	"meta",
	"capabilities",
	"node_pool_config",
	"vault",
	"consul",
}

func isNamespace(body *hclsyntax.Body) bool {
	if !hasAttribute(body, "name") {
		return false
	}

	if hasAttribute(body, "description") || hasAttribute(body, "quota") {
		return true
	}
	for _, name := range namespaceBlocks {
		if hasBlock(body, name) {
			return true
		}
	}

	return false
}

func hasAttribute(body *hclsyntax.Body, name string) bool {
	_, ok := body.Attributes[name]

	return ok
}

func hasBlock(body *hclsyntax.Body, blockType string) bool {
	_, ok := firstBlock(body, blockType)

	return ok
}

func firstBlock(body *hclsyntax.Body, blockType string) (*hclsyntax.Block, bool) {
	for _, block := range body.Blocks {
		if block.Type == blockType {
			return block, true
		}
	}

	return nil, false
}

func stringAttribute(body *hclsyntax.Body, name string) (string, bool) {
	attribute, ok := body.Attributes[name]
	if !ok {
		return "", false
	}

	value, diags := attribute.Expr.Value(nil)
	if diags.HasErrors() || !value.IsKnown() || value.IsNull() || value.Type() != cty.String {
		return "", false
	}

	return value.AsString(), true
}
