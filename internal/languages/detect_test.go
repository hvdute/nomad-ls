package languages

import (
	"errors"
	"testing"
)

func TestDetectFromSuffix(t *testing.T) {
	tests := []struct {
		filename string
		want     LanguageID
	}{
		{"job.nomad", NomadJob},
		{"job.nomad.hcl", NomadJob},
		{"job.nomad.json", NomadJob},
		{"job.json", NomadJob},
		{"policy.nomad.acl", NomadACL},
		{"agent.nomad.agent", NomadAgent},
		{"volume.nomad.csi", NomadCSIVolume},
		{"volume.nomad.dyn", NomadDynamicHostVolume},
		{"namespace.nomad.ns", NomadNapespace},
		{"pool.nomad.np", NomadNodePool},
		{"quota.nomad.rq", NomadResourceQuota},
		{"vars.nomad.var", NomadVariable},
		{"vars.nomad.vars", NomadJobVars},
		{"terraform.tfvars.vars.hcl", NomadJobVars},
		{"/tmp/dir/job.NOMAD", NomadJob},
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			got, ok := DetectFromSuffix(tt.filename)
			if !ok {
				t.Fatalf("DetectFromSuffix(%q) did not match", tt.filename)
			}
			if got != tt.want {
				t.Errorf("DetectFromSuffix(%q) = %q, want %q", tt.filename, got, tt.want)
			}
		})
	}
}

func TestDetectFromSuffixUnknown(t *testing.T) {
	for _, filename := range []string{"", "agent.hcl", "notes.txt", "job.nomadx"} {
		if got, ok := DetectFromSuffix(filename); ok {
			t.Errorf("DetectFromSuffix(%q) = %q, want no match", filename, got)
		}
	}
}

func TestDetectFromContent(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    LanguageID
	}{
		{
			name:    "job block",
			content: `job "example" {}`,
			want:    NomadJob,
		},
		{
			name:    "job variables",
			content: `variable "dc" { type = string }`,
			want:    NomadJob,
		},
		{
			name:    "job locals",
			content: `locals { dcs = ["dc1"] }`,
			want:    NomadJob,
		},
		{
			name:    "job variables block",
			content: `variables { dc = "dc1" }`,
			want:    NomadJob,
		},
		{
			name:    "node pool",
			content: `node_pool "prod" { description = "production" }`,
			want:    NomadNodePool,
		},
		{
			name:    "quota limit",
			content: "limit {\n  region = \"global\"\n  region_limit {\n    cpu = 100\n  }\n}",
			want:    NomadResourceQuota,
		},
		{
			name:    "quota namespace limit",
			content: "namespace \"prod\" {\n  region_limit {\n    cpu = 100\n  }\n}",
			want:    NomadResourceQuota,
		},
		{
			name:    "acl policy",
			content: "namespace \"default\" {\n  policy = \"write\"\n}",
			want:    NomadACL,
		},
		{
			name:    "acl capabilities",
			content: "namespace \"default\" {\n  capabilities = [\"read-job\"]\n}",
			want:    NomadACL,
		},
		{
			name:    "namespace",
			content: "name        = \"prod\"\ndescription = \"Production\"",
			want:    NomadNapespace,
		},
		{
			name:    "namespace with block",
			content: "name = \"prod\"\nmeta {\n  owner = \"team-a\"\n}",
			want:    NomadNapespace,
		},
		{
			name:    "csi volume",
			content: "id   = \"volume\"\ntype = \"csi\"",
			want:    NomadCSIVolume,
		},
		{
			name:    "dynamic host volume",
			content: "id   = \"volume\"\ntype = \"host\"",
			want:    NomadDynamicHostVolume,
		},
		{
			name:    "variable API file",
			content: "path = \"nomad/jobs/example\"\nitems {\n  key = \"value\"\n}",
			want:    NomadVariable,
		},
		{
			name:    "job variable file",
			content: "dc     = \"dc1\"\nregion = \"global\"\ncount  = 3",
			want:    NomadJobVars,
		},
		{
			name:    "agent data_dir",
			content: `data_dir = "/opt/nomad"`,
			want:    NomadAgent,
		},
		{
			name:    "agent client block",
			content: "client {\n  enabled = true\n}",
			want:    NomadAgent,
		},
		{
			name:    "agent server block",
			content: "server {\n  enabled = true\n}",
			want:    NomadAgent,
		},
		{
			name:    "agent bind_addr",
			content: `bind_addr = "0.0.0.0"`,
			want:    NomadAgent,
		},
		{
			name:    "truncated job block",
			content: `job "exa`,
			want:    NomadJob,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DetectFromContent([]byte(tt.content))
			if !ok {
				t.Fatalf("DetectFromContent did not detect a kind for:\n%s", tt.content)
			}
			if got != tt.want {
				t.Errorf("DetectFromContent = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDetectFromContentUnknown(t *testing.T) {
	for _, content := range []string{
		"",
		"   \n\t",
		"plugin \"docker\" {}",
	} {
		if got, ok := DetectFromContent([]byte(content)); ok {
			t.Errorf("DetectFromContent(%q) = %q, want no match", content, got)
		}
	}
}

func TestDetectPrecedence(t *testing.T) {
	tests := []struct {
		name       string
		languageID string
		filename   string
		content    string
		want       LanguageID
	}{
		{
			name:       "language id wins over suffix and content",
			languageID: "nomad-acl",
			filename:   "job.nomad",
			content:    `job "example" {}`,
			want:       NomadACL,
		},
		{
			name:       "suffix wins over content",
			languageID: "hcl",
			filename:   "policy.nomad.acl",
			content:    `job "example" {}`,
			want:       NomadACL,
		},
		{
			name:       "content is used for a generic hcl file",
			languageID: "hcl",
			filename:   "agent.hcl",
			content:    `data_dir = "/opt/nomad"`,
			want:       NomadAgent,
		},
		{
			name:       "suffix marks a job variable file",
			languageID: "hcl",
			filename:   "example.vars.hcl",
			content:    "dc = \"dc1\"",
			want:       NomadJobVars,
		},
		{
			name:       "empty language id falls back to the suffix",
			languageID: "",
			filename:   "volume.nomad.csi",
			want:       NomadCSIVolume,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Detect(tt.languageID, tt.filename, []byte(tt.content))
			if err != nil {
				t.Fatalf("Detect returned an error: %v", err)
			}
			if got != tt.want {
				t.Errorf("Detect = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDetectUnsupported(t *testing.T) {
	_, err := Detect("plaintext", "notes.txt", []byte("just some notes"))
	if err == nil {
		t.Fatal("Detect returned no error for an unsupported file")
	}
	if !errors.Is(err, ErrUnsupportedFileKind) {
		t.Fatalf("error %v does not wrap ErrUnsupportedFileKind", err)
	}

	var unsupported *UnsupportedFileError
	if !errors.As(err, &unsupported) {
		t.Fatalf("error %v is not an UnsupportedFileError", err)
	}
	if unsupported.Filename != "notes.txt" {
		t.Errorf("error filename = %q, want %q", unsupported.Filename, "notes.txt")
	}
}

func TestToSchemaUnknownLanguage(t *testing.T) {
	if _, err := ToSchema(LanguageID("nope"), nil); !errors.Is(err, ErrUnsupportedFileKind) {
		t.Fatalf("ToSchema returned %v, want an ErrUnsupportedFileKind error", err)
	}
}
