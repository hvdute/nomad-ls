package nomad

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSpecVersionIsSemver(t *testing.T) {
	parts := strings.Split(SpecVersion, ".")
	if len(parts) != 3 {
		t.Fatalf("SpecVersion %q is not major.minor.patch", SpecVersion)
	}

	for _, part := range parts {
		if _, err := strconv.Atoi(part); err != nil {
			t.Fatalf("SpecVersion %q contains a non-numeric component %q", SpecVersion, part)
		}
	}
}

func TestSpecDateIsValid(t *testing.T) {
	if _, err := time.Parse(time.DateOnly, SpecDate); err != nil {
		t.Fatalf("SpecDate %q is not a YYYY-MM-DD date: %v", SpecDate, err)
	}
}

func TestSpecMatchesConstants(t *testing.T) {
	if Spec.Version != SpecVersion || Spec.Date != SpecDate || Spec.Tag != SpecTag {
		t.Fatalf("Spec does not match the version constants: %+v", Spec)
	}
	if Spec.Tag != "v"+SpecVersion {
		t.Fatalf("SpecTag %q does not match SpecVersion %q", Spec.Tag, SpecVersion)
	}
	if Spec.ReleaseURL != "https://github.com/hashicorp/nomad/releases/tag/"+SpecTag {
		t.Fatalf("unexpected release URL %q", Spec.ReleaseURL)
	}
}
