package languages

import (
	"errors"
	"fmt"
)

type LanguageID string

const (
	NomadACL               LanguageID = "nomad-acl"
	NomadAgent             LanguageID = "nomad-agent"
	NomadCSIVolume         LanguageID = "nomad-csi-volume"
	NomadDynamicHostVolume LanguageID = "nomad-dynamic-host-volume"
	NomadJob               LanguageID = "nomad-job"
	NomadJobVars           LanguageID = "nomad-job-vars"
	NomadNapespace         LanguageID = "nomad-namespace"
	NomadNodePool          LanguageID = "nomad-node-pool"
	NomadResourceQuota     LanguageID = "nomad-resource-quota"
	// NomadVariable is the Nomad Variables specification for
	// `nomad var put -f`, not the job `-var-file` format. Job variable files
	// use NomadJobVars.
	NomadVariable LanguageID = "nomad-variable"
	// NomadVolume is a volume specification whose body is selected by its
	// `type` attribute. NomadCSIVolume and NomadDynamicHostVolume remain as
	// aliases for the individual volume kinds.
	NomadVolume LanguageID = "nomad-volume"
)

// ErrUnsupportedFileKind is returned when a document cannot be mapped to a
// supported Nomad document kind.
var ErrUnsupportedFileKind = errors.New("unsupported file kind")

// UnsupportedFileError reports a document whose kind could not be detected.
type UnsupportedFileError struct {
	Filename   string
	LanguageID string
}

func (e *UnsupportedFileError) Error() string {
	if e.Filename == "" {
		return fmt.Sprintf("%s: language id %q is not supported", ErrUnsupportedFileKind, e.LanguageID)
	}

	return fmt.Sprintf("%s: %q is not a supported Nomad file", ErrUnsupportedFileKind, e.Filename)
}

func (e *UnsupportedFileError) Is(target error) bool {
	return target == ErrUnsupportedFileKind
}

// languageIDs maps the language identifiers announced by clients to the
// document kind they describe.
var languageIDs = map[string]LanguageID{
	"nomad-acl":                 NomadACL,
	"nomad-agent":               NomadAgent,
	"nomad-csi-volume":          NomadCSIVolume,
	"nomad-dynamic-host-volume": NomadDynamicHostVolume,
	"nomad-job":                 NomadJob,
	"nomad-job-vars":            NomadJobVars,
	"nomad-namespace":           NomadNapespace,
	"nomad-node-pool":           NomadNodePool,
	"nomad-resource-quota":      NomadResourceQuota,
	"nomad-variable":            NomadVariable,
	"nomad-volume":              NomadVolume,
}

func (l LanguageID) String() string {
	return string(l)
}

// FromString returns the language ID for a known client language identifier.
// Unknown identifiers, including the generic "hcl" and "plaintext" ones, are
// reported as not known so that the caller can fall back to other detection
// methods.
func FromString(id string) (LanguageID, bool) {
	lang, ok := languageIDs[id]

	return lang, ok
}
