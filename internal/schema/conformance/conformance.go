// Package conformance compares the language server schemas with the generated
// Nomad specification manifest.
package conformance

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/loczek/nomad-ls/internal/nomad"
	"github.com/loczek/nomad-ls/internal/schema/job"
	"github.com/loczek/nomad-ls/internal/schema/namespace"
	"github.com/zclconf/go-cty/cty"
)

// Manifest is the generated description of the Nomad api package.
type Manifest struct {
	Nomad   ManifestNomad              `json:"nomad"`
	Package string                     `json:"package"`
	Structs map[string]*ManifestStruct `json:"structs"`
}

// ManifestNomad records the Nomad release the manifest was generated from.
type ManifestNomad struct {
	Version    string `json:"version"`
	Date       string `json:"date"`
	Tag        string `json:"tag"`
	Commit     string `json:"commit"`
	ReleaseURL string `json:"release_url"`
	RepoURL    string `json:"repo_url"`
	DocsURL    string `json:"docs_url"`
}

// ManifestStruct describes one Go struct in the Nomad api package.
type ManifestStruct struct {
	Name   string          `json:"name"`
	Doc    string          `json:"doc,omitempty"`
	Fields []ManifestField `json:"fields"`
}

// ManifestField describes one HCL-tagged struct field.
type ManifestField struct {
	Field          string `json:"field"`
	HCL            string `json:"hcl"`
	Kind           string `json:"kind"`
	GoType         string `json:"go_type"`
	UnderlyingType string `json:"underlying_type"`
	Optional       bool   `json:"optional"`
	Required       bool   `json:"required"`
	Label          bool   `json:"label"`
	Deprecated     bool   `json:"deprecated"`
	Doc            string `json:"doc,omitempty"`
}

// Gap is one accepted difference between a schema body and a Nomad struct.
type Gap struct {
	Body   string `json:"body"`
	Field  string `json:"field"`
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
	Task   string `json:"task"`
}

// KnownGaps is the allowlist file format.
type KnownGaps struct {
	Gaps []Gap `json:"gaps"`
}

const (
	GapMissingInSchema     = "missing_in_schema"
	GapExtraInSchema       = "extra_in_schema"
	GapShapeMismatch       = "shape_mismatch"
	GapTypeMismatch        = "type_mismatch"
	GapDeprecationMismatch = "deprecation_mismatch"
	GapLabelMismatch       = "label_mismatch"
)

// GapKey returns the stable identity of a gap.
func (g Gap) Key() string {
	return g.Body + "\x00" + g.Field + "\x00" + g.Kind
}

// ManifestPath is the default location of the checked-in manifest.
func ManifestPath() string {
	return "../testdata/nomad_v" + nomad.SpecVersion + ".json"
}

// KnownGapsPath is the default location of the allowlist.
func KnownGapsPath() string {
	return "../testdata/known_gaps.json"
}

// LoadManifest reads and decodes the generated manifest.
func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}

	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}

	if m.Nomad.Version != nomad.SpecVersion {
		return nil, fmt.Errorf("manifest is for Nomad %s, pinned version is %s", m.Nomad.Version, nomad.SpecVersion)
	}
	if m.Nomad.Tag != nomad.SpecTag {
		return nil, fmt.Errorf("manifest is for tag %s, pinned tag is %s", m.Nomad.Tag, nomad.SpecTag)
	}

	return &m, nil
}

// LoadKnownGaps reads and decodes the allowlist.
func LoadKnownGaps(path string) (*KnownGaps, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read known gaps: %w", err)
	}

	var gaps KnownGaps
	if err := json.Unmarshal(data, &gaps); err != nil {
		return nil, fmt.Errorf("decode known gaps: %w", err)
	}

	return &gaps, nil
}

// WriteKnownGaps writes the allowlist in a stable format.
func WriteKnownGaps(path string, gaps []Gap) error {
	sortGaps(gaps)

	data, err := json.MarshalIndent(KnownGaps{Gaps: gaps}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode known gaps: %w", err)
	}
	data = append(data, '\n')

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write known gaps: %w", err)
	}

	return nil
}

type bodyMapping struct {
	Path   string
	Struct string
}

func serviceMappings(prefix string) []bodyMapping {
	return []bodyMapping{
		{Path: prefix, Struct: "Service"},
		{Path: prefix + ".check", Struct: "ServiceCheck"},
		{Path: prefix + ".check.check_restart", Struct: "CheckRestart"},
		{Path: prefix + ".weights", Struct: "ServiceWeights"},
		{Path: prefix + ".identity", Struct: "WorkloadIdentity"},
		{Path: prefix + ".connect", Struct: "ConsulConnect"},
		{Path: prefix + ".connect.sidecar_service", Struct: "ConsulSidecarService"},
		{Path: prefix + ".connect.sidecar_service.proxy", Struct: "ConsulProxy"},
		{Path: prefix + ".connect.sidecar_service.proxy.expose", Struct: "ConsulExposeConfig"},
		{Path: prefix + ".connect.sidecar_service.proxy.expose.path", Struct: "ConsulExposePath"},
		{Path: prefix + ".connect.sidecar_service.proxy.upstreams", Struct: "ConsulUpstream"},
		{Path: prefix + ".connect.sidecar_service.proxy.transparent_proxy", Struct: "ConsulTransparentProxy"},
		{Path: prefix + ".connect.sidecar_task", Struct: "SidecarTask"},
		{Path: prefix + ".connect.gateway", Struct: "ConsulGateway"},
		{Path: prefix + ".connect.gateway.proxy", Struct: "ConsulGatewayProxy"},
		{Path: prefix + ".connect.gateway.ingress", Struct: "ConsulIngressConfigEntry"},
		{Path: prefix + ".connect.gateway.ingress.tls", Struct: "ConsulGatewayTLSConfig"},
		{Path: prefix + ".connect.gateway.ingress.tls.sds", Struct: "ConsulGatewayTLSSDSConfig"},
		{Path: prefix + ".connect.gateway.ingress.listener", Struct: "ConsulIngressListener"},
		{Path: prefix + ".connect.gateway.ingress.listener.service", Struct: "ConsulIngressService"},
		{Path: prefix + ".connect.gateway.ingress.listener.service.tls", Struct: "ConsulGatewayTLSConfig"},
		{Path: prefix + ".connect.gateway.ingress.listener.service.request_headers", Struct: "ConsulHTTPHeaderModifiers"},
		{Path: prefix + ".connect.gateway.ingress.listener.service.response_headers", Struct: "ConsulHTTPHeaderModifiers"},
		{Path: prefix + ".connect.gateway.terminating", Struct: "ConsulTerminatingConfigEntry"},
		{Path: prefix + ".connect.gateway.terminating.service", Struct: "ConsulLinkedService"},
	}
}

var mappings = buildMappings()

func buildMappings() []bodyMapping {
	m := []bodyMapping{
		{Path: "job", Struct: "Job"},
		{Path: "job.constraint", Struct: "Constraint"},
		{Path: "job.affinity", Struct: "Affinity"},
		{Path: "job.spread", Struct: "Spread"},
		{Path: "job.spread.target", Struct: "SpreadTarget"},
		{Path: "job.group", Struct: "TaskGroup"},
		{Path: "job.group.constraint", Struct: "Constraint"},
		{Path: "job.group.affinity", Struct: "Affinity"},
		{Path: "job.group.spread", Struct: "Spread"},
		{Path: "job.group.spread.target", Struct: "SpreadTarget"},
		{Path: "job.group.consul", Struct: "Consul"},
		{Path: "job.group.ephemeral_disk", Struct: "EphemeralDisk"},
		{Path: "job.group.disconnect", Struct: "DisconnectStrategy"},
		{Path: "job.group.migrate", Struct: "MigrateStrategy"},
		{Path: "job.group.network", Struct: "NetworkResource"},
		{Path: "job.group.network.port", Struct: "Port"},
		{Path: "job.group.network.dns", Struct: "DNSConfig"},
		{Path: "job.group.network.cni", Struct: "CNIConfig"},
		{Path: "job.group.reschedule", Struct: "ReschedulePolicy"},
		{Path: "job.group.restart", Struct: "RestartPolicy"},
		{Path: "job.group.scaling", Struct: "ScalingPolicy"},
		{Path: "job.group.secret", Struct: "Secret"},
		{Path: "job.group.task", Struct: "Task"},
		{Path: "job.group.task.action", Struct: "Action"},
		{Path: "job.group.task.artifact", Struct: "TaskArtifact"},
		{Path: "job.group.task.consul", Struct: "Consul"},
		{Path: "job.group.task.constraint", Struct: "Constraint"},
		{Path: "job.group.task.csi_plugin", Struct: "TaskCSIPluginConfig"},
		{Path: "job.group.task.affinity", Struct: "Affinity"},
		{Path: "job.group.task.dispatch_payload", Struct: "DispatchPayloadConfig"},
		{Path: "job.group.task.identity", Struct: "WorkloadIdentity"},
		{Path: "job.group.task.lifecycle", Struct: "TaskLifecycle"},
		{Path: "job.group.task.logs", Struct: "LogConfig"},
		{Path: "job.group.task.resources", Struct: "Resources"},
		{Path: "job.group.task.resources.device", Struct: "RequestedDevice"},
		{Path: "job.group.task.resources.numa", Struct: "NUMAResource"},
		{Path: "job.group.task.restart", Struct: "RestartPolicy"},
		{Path: "job.group.task.scaling", Struct: "ScalingPolicy"},
		{Path: "job.group.task.secret", Struct: "Secret"},
		{Path: "job.group.task.schedule", Struct: "TaskSchedule"},
		{Path: "job.group.task.schedule.cron", Struct: "TaskScheduleCron"},
		{Path: "job.group.task.template", Struct: "Template"},
		{Path: "job.group.task.template.wait", Struct: "WaitConfig"},
		{Path: "job.group.task.template.change_script", Struct: "ChangeScript"},
		{Path: "job.group.task.vault", Struct: "Vault"},
		{Path: "job.group.task.volume_mount", Struct: "VolumeMount"},
		{Path: "job.group.update", Struct: "UpdateStrategy"},
		{Path: "job.group.vault", Struct: "Vault"},
		{Path: "job.group.volume", Struct: "VolumeRequest"},
		{Path: "job.migrate", Struct: "MigrateStrategy"},
		{Path: "job.multiregion", Struct: "Multiregion"},
		{Path: "job.multiregion.strategy", Struct: "MultiregionStrategy"},
		{Path: "job.multiregion.region", Struct: "MultiregionRegion"},
		{Path: "job.parameterized", Struct: "ParameterizedJobConfig"},
		{Path: "job.periodic", Struct: "PeriodicConfig"},
		{Path: "job.reschedule", Struct: "ReschedulePolicy"},
		{Path: "job.secret", Struct: "Secret"},
		{Path: "job.ui", Struct: "JobUIConfig"},
		{Path: "job.ui.link", Struct: "JobUILink"},
		{Path: "job.update", Struct: "UpdateStrategy"},
		{Path: "job.vault", Struct: "Vault"},

		// Non-job document kinds. Each root maps to the body schema that the
		// language server selects for that kind.
		{Path: "namespace", Struct: "Namespace"},
		{Path: "namespace.capabilities", Struct: "NamespaceCapabilities"},
	}

	m = append(m, serviceMappings("job.group.service")...)
	m = append(m, serviceMappings("job.group.task.service")...)

	return m
}

// rootSchemas maps the first segment of a body path to the root body schema of
// a document kind.
var rootSchemas = map[string]*schema.BodySchema{
	"job":       job.JobSchema,
	"namespace": namespace.RootSchema,
}

func resolveBody(path string) (*schema.BodySchema, []string, error) {
	parts := strings.Split(path, ".")
	if len(parts) == 0 {
		return nil, nil, fmt.Errorf("empty body path")
	}

	root, ok := rootSchemas[parts[0]]
	if !ok {
		return nil, nil, fmt.Errorf("path %q: unknown root %q", path, parts[0])
	}

	body := root
	var labels []string

	for _, part := range parts[1:] {
		block, ok := body.Blocks[part]
		if !ok {
			return nil, nil, fmt.Errorf("path %q: block %q not found", path, part)
		}
		if block.Body == nil {
			return nil, nil, fmt.Errorf("path %q: block %q has no body", path, part)
		}

		body = block.Body
		labels = nil
		for _, label := range block.Labels {
			labels = append(labels, label.Name)
		}
	}

	return body, labels, nil
}

// FindGaps compares every mapped schema body with its Nomad struct.
func FindGaps(m *Manifest) ([]Gap, error) {
	var gaps []Gap

	for _, mapping := range mappings {
		body, labels, err := resolveBody(mapping.Path)
		if err != nil {
			return nil, err
		}

		st, ok := m.Structs[mapping.Struct]
		if !ok {
			return nil, fmt.Errorf("body %q: struct %q not found in manifest", mapping.Path, mapping.Struct)
		}

		gaps = append(gaps, bodyGaps(mapping.Path, body, labels, st)...)
	}

	sortGaps(gaps)

	return gaps, nil
}

func bodyGaps(path string, body *schema.BodySchema, labels []string, st *ManifestStruct) []Gap {
	var gaps []Gap

	apiNames := make(map[string]struct{})
	apiLabels := 0

	for _, field := range st.Fields {
		if field.Kind == "label" {
			apiLabels++
			continue
		}

		apiNames[field.HCL] = struct{}{}

		switch field.Kind {
		case "block":
			block, inBlocks := body.Blocks[field.HCL]
			_, inAttributes := body.Attributes[field.HCL]

			switch {
			case inBlocks:
				if block.IsDeprecated != field.Deprecated {
					gaps = append(gaps, deprecationGap(path, field, block.IsDeprecated))
				}
			case inAttributes:
				gaps = append(gaps, Gap{
					Body:   path,
					Field:  field.HCL,
					Kind:   GapShapeMismatch,
					Reason: "Nomad decodes this field as a block, the schema models it as an attribute",
				})
			default:
				gaps = append(gaps, Gap{
					Body:   path,
					Field:  field.HCL,
					Kind:   GapMissingInSchema,
					Reason: "Nomad struct has a block that the schema does not model",
				})
			}
		case "attribute":
			attribute, inAttributes := body.Attributes[field.HCL]
			_, inBlocks := body.Blocks[field.HCL]

			switch {
			case inAttributes:
				if attribute.IsDeprecated != field.Deprecated {
					gaps = append(gaps, deprecationGap(path, field, attribute.IsDeprecated))
				}

				if gap, ok := typeGap(path, field, attribute); ok {
					gaps = append(gaps, gap)
				}
			case inBlocks:
				gaps = append(gaps, Gap{
					Body:   path,
					Field:  field.HCL,
					Kind:   GapShapeMismatch,
					Reason: "Nomad decodes this field as an attribute, the schema models it as a block",
				})
			default:
				gaps = append(gaps, Gap{
					Body:   path,
					Field:  field.HCL,
					Kind:   GapMissingInSchema,
					Reason: "Nomad struct has an attribute that the schema does not model",
				})
			}
		}
	}

	if apiLabels != len(labels) {
		gaps = append(gaps, Gap{
			Body:  path,
			Field: "labels",
			Kind:  GapLabelMismatch,
			Reason: fmt.Sprintf("Nomad struct has %d label field(s), the schema models %d label(s)",
				apiLabels, len(labels)),
		})
	}

	for name := range body.Attributes {
		if _, ok := apiNames[name]; !ok {
			gaps = append(gaps, Gap{
				Body:   path,
				Field:  name,
				Kind:   GapExtraInSchema,
				Reason: "schema models an attribute that the Nomad struct does not have",
			})
		}
	}
	for name := range body.Blocks {
		if _, ok := apiNames[name]; !ok {
			gaps = append(gaps, Gap{
				Body:   path,
				Field:  name,
				Kind:   GapExtraInSchema,
				Reason: "schema models a block that the Nomad struct does not have",
			})
		}
	}

	return gaps
}

func deprecationGap(path string, field ManifestField, schemaDeprecated bool) Gap {
	return Gap{
		Body:  path,
		Field: field.HCL,
		Kind:  GapDeprecationMismatch,
		Reason: fmt.Sprintf("Nomad deprecated=%t, schema deprecated=%t",
			field.Deprecated, schemaDeprecated),
	}
}

func typeGap(path string, field ManifestField, attribute *schema.AttributeSchema) (Gap, bool) {
	expected, ok := goTypeToCty(field.UnderlyingType)
	if !ok {
		return Gap{}, false
	}

	actual, ok := constraintType(attribute)
	if !ok {
		return Gap{}, false
	}

	if expected.Equals(cty.DynamicPseudoType) || actual.Equals(cty.DynamicPseudoType) {
		return Gap{}, false
	}
	if expected.Equals(actual) {
		return Gap{}, false
	}

	return Gap{
		Body:  path,
		Field: field.HCL,
		Kind:  GapTypeMismatch,
		Reason: fmt.Sprintf("Nomad type %s (%s), schema type %s",
			field.UnderlyingType, expected.FriendlyName(), actual.FriendlyName()),
	}, true
}

func constraintType(attribute *schema.AttributeSchema) (cty.Type, bool) {
	if attribute.Constraint == nil {
		return cty.NilType, false
	}

	constraint, ok := attribute.Constraint.(schema.TypeAwareConstraint)
	if !ok {
		return cty.NilType, false
	}

	typ, ok := constraint.ConstraintType()
	if !ok || typ == cty.NilType {
		return cty.NilType, false
	}

	return typ, true
}

func goTypeToCty(goType string) (cty.Type, bool) {
	switch goType {
	case "string", "time.Duration":
		return cty.String, true
	case "bool":
		return cty.Bool, true
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64",
		"float32", "float64":
		return cty.Number, true
	case "any", "interface {}":
		return cty.DynamicPseudoType, true
	}

	if elem, ok := strings.CutPrefix(goType, "[]"); ok {
		elemType, ok := goTypeToCty(elem)
		if !ok {
			return cty.NilType, false
		}
		return cty.List(elemType), true
	}

	if elem, ok := strings.CutPrefix(goType, "map[string]"); ok {
		elemType, ok := goTypeToCty(elem)
		if !ok {
			return cty.NilType, false
		}
		return cty.Map(elemType), true
	}

	return cty.NilType, false
}

func sortGaps(gaps []Gap) {
	sort.Slice(gaps, func(i, j int) bool {
		if gaps[i].Body != gaps[j].Body {
			return gaps[i].Body < gaps[j].Body
		}
		if gaps[i].Field != gaps[j].Field {
			return gaps[i].Field < gaps[j].Field
		}
		return gaps[i].Kind < gaps[j].Kind
	})
}
