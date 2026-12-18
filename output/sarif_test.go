package output

import (
	"bytes"
	"encoding/json"
	"github.com/MustacheCase/zanadir/internal/sarif"
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/grading"
	"github.com/MustacheCase/zanadir/suggester"
	"github.com/stretchr/testify/assert"
)

func testSuggestions() []*suggester.CategorySuggestion {
	return []*suggester.CategorySuggestion{
		{
			ID:          "SCA",
			Name:        "SCA Open Source Tools",
			Description: "SCA tools help track open-source components.",
			Suggestions: []*suggester.Suggestion{
				{Name: "Trivy", Repository: "https://github.com/aquasecurity/trivy", Description: "A vulnerability scanner."},
				{Name: "Grype", Repository: "https://github.com/anchore/grype", Description: "Another scanner."},
			},
		},
		{
			ID:          "Coverage",
			Name:        "Coverage Tools",
			Description: "Coverage tools measure test completeness.",
		},
	}
}

func TestBuildSarifStructure(t *testing.T) {
	log := buildSarif(testSuggestions(), "", nil)

	assert.Equal(t, sarif.Version, log.Version)
	assert.Equal(t, sarif.Schema, log.Schema)
	assert.Len(t, log.Runs, 1)

	run := log.Runs[0]
	assert.Equal(t, toolName, run.Tool.Driver.Name)
	assert.Len(t, run.Tool.Driver.Rules, 2, "one rule per uncovered category")
	assert.Len(t, run.Results, 2, "one result per uncovered category")

	// Consumers drop results referencing an undeclared rule.
	declared := make(map[string]bool, len(run.Tool.Driver.Rules))
	for _, rule := range run.Tool.Driver.Rules {
		declared[rule.ID] = true
	}
	for _, result := range run.Results {
		assert.True(t, declared[result.RuleID], "result references undeclared rule %q", result.RuleID)
		assert.Equal(t, "warning", result.Level)
		assert.NotEmpty(t, result.Message.Text)
		assert.Equal(t, result.RuleID, result.PartialFingerprints["categoryId"])
	}
}

func TestSarifHelpListsTools(t *testing.T) {
	log := buildSarif(testSuggestions(), "", nil)

	var scaHelp, coverageHelp string
	for _, rule := range log.Runs[0].Tool.Driver.Rules {
		switch rule.ID {
		case "SCA":
			scaHelp = rule.Help.Text
		case "Coverage":
			coverageHelp = rule.Help.Text
		}
	}

	assert.Contains(t, scaHelp, "Trivy")
	assert.Contains(t, scaHelp, "https://github.com/aquasecurity/trivy")
	assert.Contains(t, scaHelp, "Grype")

	// No tools means no tools section.
	assert.Equal(t, "Coverage tools measure test completeness.", coverageHelp)
	assert.NotContains(t, coverageHelp, "Suggested tools")
}

func TestSarifMessageMentionsTools(t *testing.T) {
	log := buildSarif(testSuggestions(), "", nil)

	for _, result := range log.Runs[0].Results {
		if result.RuleID == "SCA" {
			assert.Contains(t, result.Message.Text, "Trivy, Grype")
		}
	}
}

func TestRenderSarifIsValidJSON(t *testing.T) {
	var buf bytes.Buffer
	assert.NoError(t, renderSarif(&buf, testSuggestions(), "", nil))
	report := buf.String()

	var decoded map[string]interface{}
	assert.NoError(t, json.Unmarshal([]byte(report), &decoded))
	assert.Equal(t, "2.1.0", decoded["version"])
	assert.True(t, strings.HasPrefix(report, "{"))
}

// SARIF requires runs[].results, so it must serialise as [] rather than null.
func TestRenderSarifWithNoSuggestions(t *testing.T) {
	var buf bytes.Buffer
	assert.NoError(t, renderSarif(&buf, nil, "", nil))
	report := buf.String()
	assert.Contains(t, report, `"results": []`)
	assert.Contains(t, report, `"rules": []`)

	var decoded map[string]interface{}
	assert.NoError(t, json.Unmarshal([]byte(report), &decoded))
}

func TestSarifResultsCarryALocation(t *testing.T) {
	log := buildSarif(testSuggestions(), ".github/workflows/ci.yml", nil)

	assert.NotEmpty(t, log.Runs[0].Results)
	for _, result := range log.Runs[0].Results {
		assert.Len(t, result.Locations, 1, "result %q must carry a location", result.RuleID)
		phys := result.Locations[0].PhysicalLocation
		assert.Equal(t, ".github/workflows/ci.yml", phys.ArtifactLocation.URI)
		assert.Equal(t, 1, phys.Region.StartLine)
	}
}

func TestSarifOmitsLocationWithoutAnAnchor(t *testing.T) {
	log := buildSarif(testSuggestions(), "", nil)

	for _, result := range log.Runs[0].Results {
		assert.Empty(t, result.Locations, "no anchor means no location rather than a wrong one")
	}
}

func TestRenderSarifSerialisesLocations(t *testing.T) {
	var buf bytes.Buffer
	assert.NoError(t, renderSarif(&buf, testSuggestions(), ".github/workflows/ci.yml", nil))
	report := buf.String()

	var decoded struct {
		Runs []struct {
			Results []struct {
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
		} `json:"runs"`
	}
	assert.NoError(t, json.Unmarshal([]byte(report), &decoded))
	assert.Len(t, decoded.Runs[0].Results[0].Locations, 1)
	assert.Equal(t, ".github/workflows/ci.yml",
		decoded.Runs[0].Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI)
}

// A weakened control is a note, not a warning: the tooling is there, so it is
// a weaker finding than a category with nothing at all.
func TestSarifReportsWeakenedControlsAsNotes(t *testing.T) {
	weaknesses := []Weakness{
		{Category: "Secrets Detection", Verdict: "advisory", Location: ".github/workflows/ci.yml"},
		{Category: "Linter", Verdict: "partial", Location: ".github/workflows/push.yml"},
	}

	log := buildSarif(testSuggestions(), "anchor.yml", weaknesses)
	run := log.Runs[0]

	notes := map[string]sarif.Result{}
	for _, result := range run.Results {
		if result.Level == "note" {
			notes[result.RuleID] = result
		}
	}
	if len(notes) != 2 {
		t.Fatalf("expected 2 note results, got %d", len(notes))
	}

	advisory, ok := notes["Secrets Detection/weakened"]
	if !ok {
		t.Fatal("expected a rule id distinct from the missing-category one")
	}
	if advisory.PartialFingerprints["verdict"] != "advisory" {
		t.Errorf("verdict fingerprint = %q", advisory.PartialFingerprints["verdict"])
	}
	// The workflow that produced the verdict beats the generic anchor.
	if len(advisory.Locations) != 1 || advisory.Locations[0].PhysicalLocation.ArtifactLocation.URI != ".github/workflows/ci.yml" {
		t.Errorf("expected the weak workflow as the location, got %+v", advisory.Locations)
	}

	declared := map[string]string{}
	for _, rule := range run.Tool.Driver.Rules {
		declared[rule.ID] = rule.DefaultConfiguration.Level
	}
	for ruleID := range notes {
		if declared[ruleID] != "note" {
			t.Errorf("rule %q declared level %q, want note", ruleID, declared[ruleID])
		}
	}
}

func TestSarifWeakenedResultWithNoLocation(t *testing.T) {
	log := buildSarif(nil, "", []Weakness{{Category: "SCA", Verdict: "advisory"}})

	results := log.Runs[0].Results
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Locations != nil {
		t.Errorf("expected no locations, got %+v", results[0].Locations)
	}
}

// Default setup has no file, so its weakness points where a missing category does.
func TestSarifWeakenedResultFallsBackToTheAnchor(t *testing.T) {
	log := buildSarif(nil, "README.md", []Weakness{{Category: "SAST", Verdict: "partial"}})

	assert.Equal(t, "README.md", log.Runs[0].Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI)
}

func TestWeakenedHelpCoversEveryVerdict(t *testing.T) {
	for _, verdict := range []string{"advisory", "partial", "unknown", ""} {
		if weakenedHelp(Weakness{Verdict: verdict}) == "" {
			t.Errorf("no help text for %q", verdict)
		}
	}
}

func TestSarifLocationIsAnEscapedURI(t *testing.T) {
	log := buildSarif(nil, "", []Weakness{{Category: "SCA", Verdict: "advisory", Location: ".github/workflows/a b#?%.yml"}})

	assert.Equal(t, ".github/workflows/a%20b%23%3F%25.yml", log.Runs[0].Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI)
}

// A control that cannot see some dependencies does block a pull request, so
// its message and help must not say it does not.
func TestWeakenedMessageFollowsTheReason(t *testing.T) {
	unaudited := Weakness{Category: "SCA", Verdict: "partial", Reason: "uv.lock installs forked from a git or URL source, which no dependency scanner can look up"}
	assert.Equal(t, "SCA tooling is present but partial: uv.lock installs forked from a git or URL source, which no dependency scanner can look up.", weakenedMessage(unaudited))
	assert.NotContains(t, weakenedHelp(unaudited), "pull requests")

	repaired := Weakness{Category: "SCA", Verdict: "advisory", Repair: "remove `continue-on-error: true` from the step"}
	assert.Equal(t, "SCA tooling is present but advisory: it runs but cannot fail the build, so nothing it finds blocks a change. Fix: remove `continue-on-error: true` from the step.", weakenedMessage(repaired))

	notRequired := Weakness{Category: "SAST", Verdict: "partial", Reason: grading.NotRequired}
	assert.Contains(t, weakenedMessage(notRequired), "so a failing run does not block a pull request.")
	assert.Contains(t, weakenedHelp(notRequired), "pull requests go unchecked")
}

func TestSarifReportsSCAEcosystemGap(t *testing.T) {
	const reason = "govulncheck checks only Go; Python dependencies detected from repository manifests have no enforcing SCA check"
	log := buildSarif(nil, "", []Weakness{{Category: "SCA", Verdict: "partial", Reason: reason}})
	run := log.Runs[0]
	if !assert.Len(t, run.Results, 1) || !assert.Len(t, run.Tool.Driver.Rules, 1) {
		return
	}
	result := run.Results[0]
	assert.Equal(t, "note", result.Level)
	assert.Equal(t, "partial", result.PartialFingerprints["verdict"])
	assert.Equal(t, "SCA tooling is present but partial: "+reason+".", result.Message.Text)
	for _, text := range []string{result.Message.Text, run.Tool.Driver.Rules[0].Help.Text} {
		assert.NotContains(t, text, "pull requests go unchecked")
		assert.NotContains(t, text, "does not block a pull request")
		assert.NotContains(t, text, "cannot fail the build")
	}
}
