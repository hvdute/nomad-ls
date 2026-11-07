package acl

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

var NamespaceSchema = &schema.BodySchema{
	Description: lang.Markdown("Grants access to one namespace. Nomad accepts a shorthand `policy` attribute, a fine-grained `capabilities` list, or both."),
	Attributes: map[string]*schema.AttributeSchema{
		"policy": {
			Description: lang.Markdown("Specifies the shorthand policy level for the namespace. `read` grants read access, `write` grants read and write access, `scale` grants access to the scaling APIs, and `deny` forbids access. Either `policy` or `capabilities` must be set."),
			Constraint: schema.OneOf{
				ReadPolicy,
				WritePolicy,
				DenyPolicy,
				ScalePolicy,
			},
			IsOptional: true,
		},
		"capabilities": {
			Description: lang.Markdown("Specifies a list of fine-grained capabilities for the namespace. Either `policy` or `capabilities` must be set."),
			Constraint:  capabilityList(namespaceCapabilities...),
			IsOptional:  true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"variables": {
			Description: lang.Markdown("Grants access to Nomad Variables in the namespace, path by path."),
			Body:        VariableSchema,
			MaxItems:    1,
		},
	},
}

var namespaceCapabilities = []schema.LiteralValue{
	DenyCapability,
	ListJobsCapability,
	ParseJobCapability,
	ReadJobCapability,
	SubmitJobCapability,
	DispatchJobCapability,
	ReadLogsCapability,
	ReadFsCapability,
	AllocExecCapability,
	AllocNodeExecCapability,
	AllocLifecycleCapability,
	CsiRegisterPluginCapability,
	CsiWriteVolumeCapability,
	CsiReadVolumeCapability,
	CsiListVolumeCapability,
	CsiMountVolumeCapability,
	HostVolumeCreateCapability,
	HostVolumeDeleteCapability,
	HostVolumeReadCapability,
	HostVolumeRegisterCapability,
	HostVolumeWriteCapability,
	ListScalingPoliciesCapability,
	ReadScalingPolicyCapability,
	ReadJobScalingCapability,
	ScaleJobCapability,
	SentinelOverrideCapability,
	SubmitRecommendationCapability,

	// Finer-grained capabilities.
	RegisterJobCapability,
	RevertJobCapability,
	DeregisterJobCapability,
	PurgeJobCapability,
	EvaluateJobCapability,
	PlanJobCapability,
	TagJobVersionCapability,
	StableJobCapability,
	FailDeploymentCapability,
	PauseDeploymentCapability,
	PromoteDeploymentCapability,
	UnblockDeploymentCapability,
	CancelDeploymentCapability,
	SetAllocHealthDeploymentCapability,
	ForcePeriodicJobCapability,
	PauseAllocationCapability,
	GcAllocationCapability,
	DeleteServiceRegistrationCapability,
}

var VariableSchema = &schema.BodySchema{
	Description: lang.Markdown("Grants access to Variables at one or more paths. Each `path` block grants capabilities for the paths that match its label."),
	Blocks: map[string]*schema.BlockSchema{
		"path": {
			Description: lang.Markdown("Grants capabilities for Variables at the path pattern in the block label, such as `path \"nomad/jobs/example/*\" { ... }`."),
			Labels: []*schema.LabelSchema{
				{Name: "path", Completable: true},
			},
			Body: VariablePathSchema,
		},
	},
}

var VariablePathWritePolicy = schema.LiteralValue{
	Value:       cty.StringVal("write"),
	Description: lang.Markdown("Create or update Variables at this path. Includes the \"list\" capability but not the \"read\" or \"destroy\" capabilities."),
}
var VariablePathReadPolicy = schema.LiteralValue{
	Value:       cty.StringVal("read"),
	Description: lang.Markdown("Read the decrypted contents of Variables at this path. Also includes the \"list\" capability"),
}
var VariablePathListPolicy = schema.LiteralValue{
	Value:       cty.StringVal("list"),
	Description: lang.Markdown("List the metadata but not contents of Variables at this path."),
}
var VariablePathDestroyPolicy = schema.LiteralValue{
	Value:       cty.StringVal("destroy"),
	Description: lang.Markdown("Delete Variables at this path."),
}
var VariablePathDenyPolicy = schema.LiteralValue{
	Value:       cty.StringVal("deny"),
	Description: lang.Markdown("No permissions at this path. Deny takes precedence over other capabilities."),
}

var VariablePathSchema = &schema.BodySchema{
	Attributes: map[string]*schema.AttributeSchema{
		"capabilities": {
			Description: lang.Markdown("Specifies the capabilities granted for Variables at this path."),
			Constraint: capabilityList(
				VariablePathWritePolicy,
				VariablePathReadPolicy,
				VariablePathListPolicy,
				VariablePathDestroyPolicy,
				VariablePathDenyPolicy,
			),
			IsRequired: true,
		},
	},
}
