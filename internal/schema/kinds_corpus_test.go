package schema_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/loczek/nomad-ls/internal/languages"
)

// kindCorpusCase maps a non-job document kind to its corpus directory.
type kindCorpusCase struct {
	languageID languages.LanguageID
	dir        string
}

var kindCorpusCases = []kindCorpusCase{
	{languages.NomadAgent, "agent"},
	{languages.NomadNapespace, "namespace"},
	{languages.NomadNodePool, "node-pool"},
	{languages.NomadResourceQuota, "quota"},
	{languages.NomadACL, "acl"},
	{languages.NomadCSIVolume, "csi-volume"},
	{languages.NomadDynamicHostVolume, "dynamic-host-volume"},
	{languages.NomadVariable, "variable"},
	{languages.NomadJobVars, "job-vars"},
}

// TestKindCorpus validates one or more representative files per non-job
// document kind. Every file must be clean: a non-job kind may not receive
// false "unexpected" or "required" diagnostics.
func TestKindCorpus(t *testing.T) {
	for _, tc := range kindCorpusCases {
		t.Run(tc.dir, func(t *testing.T) {
			dir := filepath.Join(corpusDir, kindCorpusDir, tc.dir)

			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("read corpus dir: %v", err)
			}

			var files []string
			for _, entry := range entries {
				if entry.IsDir() {
					continue
				}
				files = append(files, filepath.Join(dir, entry.Name()))
			}
			if len(files) == 0 {
				t.Fatalf("kind %q has no corpus file in %s", tc.languageID, dir)
			}

			for _, file := range files {
				t.Run(filepath.Base(file), func(t *testing.T) {
					requireNoDiagnostics(t, validateKindFile(t, tc.languageID, file))
				})
			}
		})
	}
}
