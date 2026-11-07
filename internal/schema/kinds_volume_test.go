package schema_test

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/languages"
)

const (
	csiVolumeCreate = `
id        = "csi-volume"
name      = "csi-volume"
type      = "csi"
plugin_id = "aws-ebs0"

capacity_min = "10GiB"
capacity_max = "20GiB"

capability {
  access_mode     = "single-node-writer"
  attachment_mode = "file-system"
}
`

	csiVolumeRegister = csiVolumeCreate + `
external_id = "vol-0123456789abcdef0"
`

	hostVolumeCreate = `
name      = "data"
type      = "host"
plugin_id = "mkdir"

capacity_min = "10GiB"
capacity_max = "10GiB"
`

	hostVolumeRegister = `
name      = "data"
type      = "host"
node_id   = "f4e0b3c1-0000-0000-0000-000000000000"
host_path = "/var/lib/nomad/volumes/data"
capacity  = "50GiB"
`
)

func TestVolumeCSICreate(t *testing.T) {
	// Creating a CSI volume must not require external_id, snapshot_id, or
	// mount_options.
	requireCleanKind(t, languages.NomadCSIVolume, csiVolumeCreate)
	requireCleanKind(t, languages.NomadVolume, csiVolumeCreate)
}

func TestVolumeCSIRegister(t *testing.T) {
	requireCleanKind(t, languages.NomadCSIVolume, csiVolumeRegister)
	requireCleanKind(t, languages.NomadVolume, csiVolumeRegister)
}

func TestVolumeHostCreate(t *testing.T) {
	// Creating a dynamic host volume requires plugin_id and must not require
	// node_id, host_path, or capability.
	requireCleanKind(t, languages.NomadDynamicHostVolume, hostVolumeCreate)
	requireCleanKind(t, languages.NomadVolume, hostVolumeCreate)
}

func TestVolumeHostRegister(t *testing.T) {
	// Registering a dynamic host volume requires node_id and host_path and
	// must not require plugin_id or capability.
	requireCleanKind(t, languages.NomadDynamicHostVolume, hostVolumeRegister)
	requireCleanKind(t, languages.NomadVolume, hostVolumeRegister)
}

func TestVolumeHostCreateRequiresPlugin(t *testing.T) {
	requireKindError(t, languages.NomadVolume, `
name = "data"
type = "host"
`, `Required attribute "plugin_id" not specified`, `An attribute named "plugin_id" is required here`)
}

func TestVolumeHostRegisterRequiresNodeID(t *testing.T) {
	requireKindError(t, languages.NomadVolume, `
name      = "data"
type      = "host"
host_path = "/var/lib/nomad/volumes/data"
`, `Required attribute "node_id" not specified`, `An attribute named "node_id" is required here`)
}

func TestVolumeCSICreateDoesNotRequireSnapshot(t *testing.T) {
	// A create file without snapshot_id or clone_id is valid.
	diags := validateKindSource(t, languages.NomadCSIVolume, csiVolumeCreate)
	requireNoDiagnostics(t, diags)
}

func TestVolumeHostVolumeInCSIBody(t *testing.T) {
	src := `
id        = "volume"
name      = "volume"
type      = "host"
plugin_id = "mkdir"
node_id   = "f4e0b3c1-0000-0000-0000-000000000000"
host_path = "/var/lib/nomad/volumes/data"

capability {
  access_mode     = "single-node-writer"
  attachment_mode = "file-system"
}
`

	diags := validateKindSource(t, languages.NomadCSIVolume, src)

	requireDiagnostic(t, diags, hcl.DiagError, `Invalid attribute value`, `"host" is not one of "csi"`)
	requireDiagnostic(t, diags, hcl.DiagError, "Unexpected attribute", `An attribute named "host_path" is not expected here`)
}

func TestVolumeHostPathOnCSI(t *testing.T) {
	src := csiVolumeRegister + `
host_path = "/var/lib/nomad/volumes/data"
`

	requireKindError(t, languages.NomadCSIVolume, src,
		"Unexpected attribute", `An attribute named "host_path" is not expected here`)
}

func TestVolumeTypeCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadVolume, `
__CURSOR__
`)

	requireCompletion(t, candidates, "type")
}

func TestVolumeTypeValueCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadVolume, `
type = "__CURSOR__"
`)

	requireCompletion(t, candidates, "csi", "host")
}

func TestVolumeTypeSelectsBody(t *testing.T) {
	// A CSI file must offer CSI fields and not host-only fields.
	csiCandidates := completionAtKindCursor(t, languages.NomadVolume, `
type = "csi"
__CURSOR__
`)
	requireCompletion(t, csiCandidates, "external_id", "snapshot_id", "plugin_id", "capability")

	hostCandidates := completionAtKindCursor(t, languages.NomadVolume, `
type = "host"
__CURSOR__
`)
	requireCompletion(t, hostCandidates, "host_path", "node_id", "plugin_id", "capability")
}

func TestVolumeCloneIDOnHost(t *testing.T) {
	src := hostVolumeCreate + `
clone_id = "vol-0123456789abcdef0"
`

	requireKindError(t, languages.NomadVolume, src,
		"Unexpected attribute", `An attribute named "clone_id" is not expected here`)
}

func TestVolumeHostParametersObjectForm(t *testing.T) {
	// Nomad decodes the volume spec with hcl.DecodeObject plus
	// mapstructure.WeakDecode, so the plugin parameters can be written as an
	// object assignment as well as a block.
	requireCleanKind(t, languages.NomadDynamicHostVolume, hostVolumeCreate+`
parameters = {
  uid = "1000"
  gid = "1000"
}
`)
	requireCleanKind(t, languages.NomadDynamicHostVolume, hostVolumeCreate+`
parameters {
  uid = "1000"
  gid = "1000"
}
`)
	requireCleanKind(t, languages.NomadVolume, hostVolumeCreate+`
parameters = {
  uid = "1000"
}
`)
}

func TestVolumeCSIParametersObjectForm(t *testing.T) {
	requireCleanKind(t, languages.NomadCSIVolume, csiVolumeCreate+`
parameters = {
  skuname = "Premium_LRS"
}

secrets = {
  example_secret = "xyzzy"
}

context = {
  endpoint = "http://192.168.1.101:9425"
}
`)
}
