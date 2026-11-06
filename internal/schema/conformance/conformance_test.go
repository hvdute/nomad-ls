package conformance

import (
	"flag"
	"os"
	"regexp"
	"strings"
	"testing"
)

var updateGaps = flag.Bool("update-gaps", false, "rewrite known_gaps.json from the current schema")

var taskPattern = regexp.MustCompile(`^(FND|SPEC|VAL|LSP|WS|KIND|REL)-\d{2}$`)

func TestConformance(t *testing.T) {
	manifest, err := LoadManifest(ManifestPath())
	if err != nil {
		t.Fatal(err)
	}

	gaps, err := FindGaps(manifest)
	if err != nil {
		t.Fatal(err)
	}

	if *updateGaps {
		known := &KnownGaps{}
		if existing, err := LoadKnownGaps(KnownGapsPath()); err == nil {
			known = existing
		}
		if err := WriteKnownGaps(KnownGapsPath(), mergeGaps(gaps, known.Gaps)); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %d known gaps to %s", len(gaps), KnownGapsPath())
		return
	}

	known, err := LoadKnownGaps(KnownGapsPath())
	if err != nil {
		t.Fatal(err)
	}

	knownByKey := make(map[string]Gap, len(known.Gaps))
	for _, gap := range known.Gaps {
		if _, ok := knownByKey[gap.Key()]; ok {
			t.Errorf("duplicate known gap: body=%q field=%q kind=%q", gap.Body, gap.Field, gap.Kind)
			continue
		}
		knownByKey[gap.Key()] = gap

		if strings.TrimSpace(gap.Reason) == "" {
			t.Errorf("known gap has no reason: body=%q field=%q kind=%q", gap.Body, gap.Field, gap.Kind)
		}
		if !taskPattern.MatchString(gap.Task) {
			t.Errorf("known gap has invalid task %q: body=%q field=%q kind=%q",
				gap.Task, gap.Body, gap.Field, gap.Kind)
		}
	}

	gapByKey := make(map[string]Gap, len(gaps))
	for _, gap := range gaps {
		gapByKey[gap.Key()] = gap
	}

	for _, gap := range gaps {
		if _, ok := knownByKey[gap.Key()]; !ok {
			t.Errorf("unexpected difference: body=%q field=%q kind=%q (%s)",
				gap.Body, gap.Field, gap.Kind, gap.Reason)
		}
	}

	for _, gap := range known.Gaps {
		if _, ok := gapByKey[gap.Key()]; !ok {
			t.Errorf("stale known gap: body=%q field=%q kind=%q (task %s)",
				gap.Body, gap.Field, gap.Kind, gap.Task)
		}
	}
}

func mergeGaps(current, known []Gap) []Gap {
	knownByKey := make(map[string]Gap, len(known))
	for _, gap := range known {
		knownByKey[gap.Key()] = gap
	}

	merged := make([]Gap, 0, len(current))
	for _, gap := range current {
		if existing, ok := knownByKey[gap.Key()]; ok {
			gap.Reason = existing.Reason
			gap.Task = existing.Task
		}
		merged = append(merged, gap)
	}

	sortGaps(merged)

	return merged
}

func TestManifestMatchesPin(t *testing.T) {
	if _, err := LoadManifest(ManifestPath()); err != nil {
		t.Fatal(err)
	}
}

func TestKnownGapsFileExists(t *testing.T) {
	if _, err := os.Stat(KnownGapsPath()); err != nil {
		t.Fatalf("known gaps allowlist is missing: %v", err)
	}
}
