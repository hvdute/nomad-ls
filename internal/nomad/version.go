// Package nomad records the Nomad release that the language server schemas
// are pinned to.
//
// To update the pin, change the constants below and regenerate the spec
// manifest:
//
//	go run ./tools/specgen -nomad-dir /path/to/nomad
package nomad

const (
	// SpecVersion is the Nomad release whose specification the schemas model.
	SpecVersion = "2.1.1"
	// SpecDate is the release date of SpecVersion.
	SpecDate = "2026-10-29"
	// SpecTag is the git tag of SpecVersion.
	SpecTag = "v" + SpecVersion
	// SpecCommit is the commit that SpecTag points at.
	SpecCommit = "d0f21042997689c7690421ede8849be694e2ce46"
	// SpecReleaseURL is the release page of SpecVersion.
	SpecReleaseURL = "https://github.com/hashicorp/nomad/releases/tag/" + SpecTag
	// SpecRepoURL is the source repository of the reference release.
	SpecRepoURL = "https://github.com/hashicorp/nomad"
	// SpecDocsURL is the job specification reference documentation.
	SpecDocsURL = "https://developer.hashicorp.com/nomad/docs/job-specification"
)

// SpecInfo describes the pinned reference release.
type SpecInfo struct {
	Version    string
	Date       string
	Tag        string
	Commit     string
	ReleaseURL string
	RepoURL    string
	DocsURL    string
}

// Spec is the pinned reference release. It is the single source of truth for
// code that needs more than the individual constants.
var Spec = SpecInfo{
	Version:    SpecVersion,
	Date:       SpecDate,
	Tag:        SpecTag,
	Commit:     SpecCommit,
	ReleaseURL: SpecReleaseURL,
	RepoURL:    SpecRepoURL,
	DocsURL:    SpecDocsURL,
}
