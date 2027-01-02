package rules_test

import (
	"testing"

	"github.com/MustacheCase/zanadir/language"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/rules"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetCategoryRules(t *testing.T) {
	// Initialize the service using the embedded rules.
	rs, err := rules.NewRulesService()
	if err != nil {
		t.Fatalf("failed to initialize rules service: %v", err)
	}

	// Change "testCategory" to a category that exists in your embedded JSON file.
	result := rs.GetCategoryRules(models.CategoryTitle("SCA"))
	if len(result) == 0 {
		t.Fatalf("expected at least one rule in category 'testCategory'")
	}
}

// Guards against a rule naming an applyOn selector or category that nothing
// handles, which leaves it silently matching nothing.
func TestEmbeddedRulesAreValid(t *testing.T) {
	_, err := rules.NewRulesService()
	assert.NoError(t, err)
}

// A weakenedWhen that is written wrongly would silently check nothing, which
// is the failure this project keeps getting bitten by.
func TestValidateWeakenedRejectsBadChecks(t *testing.T) {
	tests := []struct {
		name     string
		check    rules.FileWeakenedWhen
		contains string
	}{
		{
			name:     "neither runMatches nor input",
			check:    rules.FileWeakenedWhen{Verdict: "advisory"},
			contains: "needs runMatches or input",
		},
		{
			name:     "both runMatches and input",
			check:    rules.FileWeakenedWhen{RunMatches: "x", Input: "y", Equals: "z", Verdict: "advisory"},
			contains: "not both",
		},
		{
			name:     "an input with nothing to compare against",
			check:    rules.FileWeakenedWhen{Input: "soft_fail", Verdict: "advisory"},
			contains: "needs equals",
		},
		{
			name:     "a verdict grading would not report",
			check:    rules.FileWeakenedWhen{RunMatches: "x", Verdict: "enforcing"},
			contains: "expected one of",
		},
		{
			name:     "no verdict at all",
			check:    rules.FileWeakenedWhen{RunMatches: "x"},
			contains: "expected one of",
		},
		{
			name:     "a regex that does not compile",
			check:    rules.FileWeakenedWhen{RunMatches: "[unclosed", Verdict: "advisory"},
			contains: "error parsing regexp",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := rules.ValidateRulesForTest([]rules.FileRule{{
				ID:         "x-rule",
				ApplyOn:    []string{rules.FieldJobRun},
				Categories: []string{"SCA"},
				Regex:      "x",
				Weakened:   []rules.FileWeakenedWhen{tt.check},
			}})
			assert.Error(t, err)
			assert.Contains(t, err.Error(), tt.contains)
		})
	}
}

// The shipped rules must actually carry their checks through to compiled form,
// or the feature is dead data in a YAML file.
func TestEmbeddedRulesCarryWeakenedChecks(t *testing.T) {
	rs, err := rules.NewRulesService()
	assert.NoError(t, err)

	byID := map[string]*rules.Rule{}
	for _, category := range models.CategoryTitles {
		for _, r := range rs.GetCategoryRules(category) {
			byID[r.ID] = r
		}
	}

	gitleaks := byID["gitleaks-rule"]
	require.NotNil(t, gitleaks)
	require.NotEmpty(t, gitleaks.Weakened)
	assert.True(t, gitleaks.Weakened[0].RunMatches.MatchString("gitleaks detect --exit-code 0"))
	assert.False(t, gitleaks.Weakened[0].RunMatches.MatchString("gitleaks detect --exit-code 1"))

	for id, gate := range map[string]string{
		"polaris-rule":      "polaris audit --set-exit-code-on-danger",
		"guarddog-rule":     "guarddog pypi verify requirements.txt --exit-non-zero-on-finding",
		"trivy-rule":        "trivy fs --exit-code 1 .",
		"trivy-config-rule": "trivy config --exit-code 1 .",
		"trivy-secret-rule": "trivy fs --scanners secret --exit-code 1 .",
		"grype-rule":        "grype dir:. --fail-on high",
		"kubescape-rule":    "kubescape scan --severity-threshold high .",
		"semgrep-rule":      "semgrep ci",
		"trufflehog-rule":   "trufflehog git file://. --fail",
	} {
		require.NotNil(t, byID[id], id)
		require.NotNil(t, byID[id].ExitsZero, id)
		assert.True(t, byID[id].ExitsZero.RunMatches.MatchString(gate), id)
	}
	trivy := byID["trivy-rule"].ExitsZero
	guarddog := byID["guarddog-rule"].ExitsZero
	assert.False(t, guarddog.RunMatches.MatchString("guarddog npm scan express"))
	assert.False(t, guarddog.RunMatches.MatchString("guarddog npm scan express --exit-non-zero-on-finding-extra"))
	assert.False(t, guarddog.RunMatches.MatchString("guarddog npm scan express --exit-non-zero-on-findings"))
	assert.False(t, trivy.RunMatches.MatchString("trivy fs --exit-code 0 ."))
	assert.True(t, trivy.UnknownWhen.MatchString("trivy fs -c ci/trivy.yaml ."))
	assert.Equal(t, []string{"trivy.yaml"}, trivy.ConfigFiles)
	flawfinder := byID["flawfinder-rule"]
	require.NotNil(t, flawfinder)
	require.NotNil(t, flawfinder.ExitsZero)
	assert.Equal(t, "arguments", flawfinder.ExitsZero.Input)
	assert.True(t, flawfinder.ExitsZero.RunMatches.MatchString("--error-level=4 --sarif ./"))
	assert.Nil(t, flawfinder.Unless)
	require.NotNil(t, flawfinder.UnlessPackage)
	assert.True(t, flawfinder.UnlessPackage.MatchString("david-a-wheeler/flawfinder"))
	assert.False(t, byID["trufflehog-rule"].ExitsZero.RunMatches.MatchString("trufflehog git file://. --fail-on-scan-errors"))
	assert.False(t, byID["kubescape-rule"].ExitsZero.RunMatches.MatchString("kubescape scan --compliance-threshold 0"))
	kubescape := byID["kubescape-rule"].ExitsZero
	assert.False(t, kubescape.RunMatches.MatchString("kubescape scan --fail-threshold 0 ."), "ignored by current kubescape")
	assert.True(t, kubescape.UnknownWhen.MatchString("kubescape scan --fail-threshold 0 ."))
	assert.True(t, kubescape.UnknownWhen.MatchString("kubescape scan -t 10 ."))
	polaris := byID["polaris-rule"].ExitsZero
	assert.True(t, polaris.RunMatches.MatchString("polaris audit --set-exit-code-below-score=90"))
	assert.True(t, polaris.RunMatches.MatchString("polaris audit --set-exit-code-on-danger=true"))
	assert.False(t, polaris.RunMatches.MatchString("polaris audit --set-exit-code-on-danger=false"))
	assert.False(t, polaris.RunMatches.MatchString("polaris audit --set-exit-code-below-score 0"))
	assert.False(t, polaris.RunMatches.MatchString("polaris audit --format pretty"))

	tfsec := byID["tfsec-rule"]
	assert.NotNil(t, tfsec)
	var hasInput bool
	for _, check := range tfsec.Weakened {
		if check.Input == "soft_fail" && check.Equals == "true" {
			hasInput = true
		}
	}
	assert.True(t, hasInput, "tfsec should be weakened by soft_fail: true")

	for _, id := range []string{"checkov-rule", "tfsec-rule"} {
		softFail := byID[id].Weakened[0].RunMatches
		assert.True(t, softFail.MatchString("checkov -d . --soft-fail"), id)
		assert.True(t, softFail.MatchString("checkov -d . --soft-fail --quiet"), id)
		assert.False(t, softFail.MatchString("checkov -d . --soft-fail-on CKV_AWS_20"), "%s: --soft-fail-on softens only the listed checks", id)
	}
}

func TestCustomRuleJoinsTheCatalogue(t *testing.T) {
	rs, err := rules.NewRulesService(rules.FileRule{
		ID:         "acme-scan",
		ApplyOn:    []string{rules.FieldJobRun},
		Categories: []string{"sast"},
		Regex:      `\bacme-scan\b`,
	})
	assert.NoError(t, err)

	var ids []string
	for _, r := range rs.GetCategoryRules(models.CategoryTitle("SAST")) {
		ids = append(ids, r.ID)
	}
	assert.Contains(t, ids, "acme-scan")
	assert.Contains(t, ids, "semgrep-rule")
}

func TestCustomRulesAreChecked(t *testing.T) {
	valid := func() rules.FileRule {
		return rules.FileRule{ID: "acme", ApplyOn: []string{rules.FieldJobRun}, Categories: []string{"SAST"}, Regex: "acme"}
	}
	tests := []struct {
		name     string
		edit     func(*rules.FileRule)
		contains string
	}{
		{"no id", func(r *rules.FileRule) { r.ID = "" }, "needs an id"},
		{"embedded id", func(r *rules.FileRule) { r.ID = "semgrep-rule" }, "already taken"},
		{"no regex", func(r *rules.FileRule) { r.Regex = "" }, "needs a regex"},
		{"bad regex", func(r *rules.FileRule) { r.Regex = "acme(" }, "regex"},
		{"no applyOn", func(r *rules.FileRule) { r.ApplyOn = nil }, "needs applyOn"},
		{"bad applyOn", func(r *rules.FileRule) { r.ApplyOn = []string{"Job.Steps"} }, "unknown applyOn"},
		{"no category", func(r *rules.FileRule) { r.Categories = nil }, "at least one category"},
		{"bad category", func(r *rules.FileRule) { r.Categories = []string{"Fuzzing"} }, "unknown category"},
		{"bad unless", func(r *rules.FileRule) { r.Unless = "--dry-run(" }, "unless"},
		{"unlessPackage without a name match", func(r *rules.FileRule) { r.UnlessPackage = "acme/action" }, "unlessPackage only qualifies"},
		{"bad unlessPackage", func(r *rules.FileRule) {
			r.ApplyOn = []string{rules.FieldArtifactName}
			r.UnlessPackage = "acme("
		}, "unlessPackage"},
		{"bad weakenedWhen", func(r *rules.FileRule) {
			r.Weakened = []rules.FileWeakenedWhen{{RunMatches: "--dry-run", Verdict: "broken"}}
		}, "verdict"},
		{"exitsZeroUnless without commands", func(r *rules.FileRule) {
			r.ApplyOn = []string{rules.FieldJobPackage}
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{RunMatches: "--fail"}
		}, "applyOn needs Job.Run"},
		{"exitsZeroUnless without runMatches", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{UnknownWhen: "--config"}
		}, "needs runMatches"},
		{"exitsZeroUnless never without commands or packages", func(r *rules.FileRule) {
			r.ApplyOn = []string{rules.FieldArtifactName}
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{Never: true}
		}, "needs Job.Run or Job.Package"},
		{"exitsZeroUnless never with runMatches", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{Never: true, RunMatches: "--fail"}
		}, "never cannot be set"},
		{"exitsZeroUnless never with input", func(r *rules.FileRule) {
			r.ApplyOn = []string{rules.FieldJobPackage}
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{Never: true, Input: "arguments"}
		}, "never cannot be set"},
		{"exitsZeroUnless never with unknownWhen", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{Never: true, UnknownWhen: "--config"}
		}, "never cannot be set"},
		{"exitsZeroUnless never with configFiles", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{Never: true, ConfigFiles: []string{"acme.yaml"}}
		}, "never cannot be set"},
		{"exitsZeroUnless never with hookRewrites", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{Never: true, HookRewrites: true}
		}, "never cannot be set"},
		{"exitsZeroUnless never with failWith", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{Never: true, FailWith: "--fail"}
		}, "never cannot be set"},
		{"failWith that would not make the tool fail", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{RunMatches: "--exit-code[= ]+0*[1-9]", FailWith: "--exit-code 0"}
		}, "does not match runMatches"},
		{"separateStep without failWith", func(r *rules.FileRule) {
			r.ApplyOn = []string{rules.FieldJobPackage}
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{RunMatches: "^true$", Input: "test", SeparateStep: true}
		}, "separateStep needs input and failWith"},
		{"exitsZeroUnless input without packages", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{RunMatches: "--fail", Input: "arguments"}
		}, "input needs Job.Package in applyOn"},
		{"bad exitsZeroUnless regex", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{RunMatches: "--fail", UnknownWhen: "--config("}
		}, "exitsZeroUnless"},
		{"config file outside the repository", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{RunMatches: "--fail", ConfigFiles: []string{"../acme.yaml"}}
		}, "not a path inside the repository"},
		{"config file given absolutely", func(r *rules.FileRule) {
			r.ExitsZeroUnless = &rules.FileExitsZeroUnless{RunMatches: "--fail", ConfigFiles: []string{"/etc/acme.yaml"}}
		}, "not a path inside the repository"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := valid()
			tt.edit(&r)
			_, err := rules.NewRulesService(r)
			assert.ErrorContains(t, err, tt.contains)
		})
	}
}

func TestCustomRuleIDsMustBeUnique(t *testing.T) {
	r := rules.FileRule{ID: "acme", ApplyOn: []string{rules.FieldJobRun}, Categories: []string{"SAST"}, Regex: "acme"}
	_, err := rules.NewRulesService(r, r)
	assert.ErrorContains(t, err, "already taken")
}

func TestCustomRuleExitsZeroInput(t *testing.T) {
	for name, fields := range map[string][]string{
		"package only":        {rules.FieldJobPackage},
		"package and command": {rules.FieldJobPackage, rules.FieldJobRun},
	} {
		t.Run(name, func(t *testing.T) {
			rs, err := rules.NewRulesService(rules.FileRule{
				ID: "acme", ApplyOn: fields, Categories: []string{"SAST"}, Regex: "acme",
				ExitsZeroUnless: &rules.FileExitsZeroUnless{RunMatches: "--fail", Input: "arguments"},
			})
			require.NoError(t, err)
			rule := findRule(t, rs, "acme")
			require.NotNil(t, rule.ExitsZero)
			assert.Equal(t, "arguments", rule.ExitsZero.Input)
			assert.True(t, rule.ExitsZero.RunMatches.MatchString("--fail"))
		})
	}
	t.Run("never on Job.Package without input", func(t *testing.T) {
		rs, err := rules.NewRulesService(rules.FileRule{
			ID: "acme", ApplyOn: []string{rules.FieldJobPackage}, Categories: []string{"SAST"}, Regex: "acme/action",
			ExitsZeroUnless: &rules.FileExitsZeroUnless{Never: true},
		})
		require.NoError(t, err)
		rule := findRule(t, rs, "acme")
		require.NotNil(t, rule.ExitsZero)
		assert.True(t, rule.ExitsZero.Never)
		assert.Nil(t, rule.ExitsZero.RunMatches)
	})
}

func TestRuleEcosystemsValidation(t *testing.T) {
	for _, tt := range []struct {
		name       string
		ecosystems []string
		invalid    string
	}{
		{name: "omitted"},
		{name: "empty", ecosystems: []string{}},
		{name: "canonical names", ecosystems: language.Names()},
		{name: "unknown", ecosystems: []string{"Elixir"}, invalid: "Elixir"},
		{name: "lowercase", ecosystems: []string{"go"}, invalid: "go"},
		{name: "empty name", ecosystems: []string{""}, invalid: "empty"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rule := rules.FileRule{ID: "ecosystem-check", ApplyOn: []string{rules.FieldJobRun}, Categories: []string{"SCA"}, Regex: "scan", Ecosystems: tt.ecosystems}
			// Exercise the shared validation directly and the custom loader.
			err := rules.ValidateRulesForTest([]rules.FileRule{rule})
			_, loadErr := rules.NewRulesService(rule)
			if tt.invalid == "" {
				require.NoError(t, err)
				require.NoError(t, loadErr)
			} else {
				for _, got := range []error{err, loadErr} {
					require.ErrorContains(t, got, `rule "ecosystem-check": unknown ecosystem`)
					if tt.invalid != "empty" {
						assert.Contains(t, got.Error(), tt.invalid)
					}
				}
			}
		})
	}
}

func TestCustomRuleCarriesEcosystems(t *testing.T) {
	ecosystems := []string{language.Go, language.Python}
	rs, err := rules.NewRulesService(rules.FileRule{
		ID: "custom-ecosystems", ApplyOn: []string{rules.FieldJobRun}, Categories: []string{"SCA"}, Regex: "custom", Ecosystems: ecosystems,
	})
	require.NoError(t, err)
	var custom *rules.Rule
	for _, rule := range rs.GetCategoryRules(models.CategoryTitle("SCA")) {
		if rule.ID == "custom-ecosystems" {
			custom = rule
		}
	}
	require.NotNil(t, custom)
	assert.Equal(t, ecosystems, custom.Ecosystems)
	ecosystems[0] = language.Rust
	assert.Equal(t, []string{language.Go, language.Python}, custom.Ecosystems, "compiled metadata must not alias the caller's slice")
}

func TestCustomRuleCarriesLanguages(t *testing.T) {
	file := rules.FileRule{
		ID: "custom-languages", ApplyOn: []string{rules.FieldJobRun}, Categories: []string{"SAST"}, Regex: "custom",
		Languages: map[string][]string{"Go": {language.Go}, "go": {language.Go}, "none": {}},
	}
	rs, err := rules.NewRulesService(file)
	require.NoError(t, err)
	var custom *rules.Rule
	for _, rule := range rs.GetCategoryRules(models.SAST) {
		if rule.ID == "custom-languages" {
			custom = rule
		}
	}
	require.NotNil(t, custom)
	assert.Equal(t, map[string][]string{"go": {language.Go, language.Go}, "none": nil}, custom.Languages)
	file.Languages["go"][0] = language.Rust
	assert.Equal(t, []string{language.Go, language.Go}, custom.Languages["go"], "compiled metadata must not alias the caller's slice")

	file.Languages = map[string][]string{"kotlin": {"Kotlin"}}
	_, err = rules.NewRulesService(file)
	require.ErrorContains(t, err, `rule "custom-languages": --language kotlin analyses unknown language "Kotlin"`)
}

func TestEmbeddedSCAEcosystems(t *testing.T) {
	want := map[string][]string{
		"govulncheck-rule":           {language.Go},
		"nancy-rule":                 {language.Go},
		"pip-audit-rule":             {language.Python},
		"pysentry-rule":              {language.Python},
		"safety-rule":                {language.Python},
		"bundler-audit-rule":         {language.Ruby},
		"cargo-audit-rule":           {language.Rust},
		"cargo-vet-rule":             {language.Rust},
		"cargo-deny-advisories-rule": {language.Rust},
		"npm-audit-rule":             {language.JavaScript},
		"audit-ci-rule":              {language.JavaScript},
		"retire-js-rule":             {language.JavaScript},
		"composer-audit-rule":        {language.PHP},
	}
	rs, err := rules.NewRulesService()
	require.NoError(t, err)
	for _, rule := range rs.GetCategoryRules(models.CategoryTitle("SCA")) {
		if ecosystems, ok := want[rule.ID]; ok {
			assert.Equal(t, ecosystems, rule.Ecosystems, rule.ID)
			delete(want, rule.ID)
		} else {
			assert.Empty(t, rule.Ecosystems, "%s must remain unrestricted", rule.ID)
		}
	}
	assert.Empty(t, want, "all scoped rules must be present")
}

// A build setting is read from the build files of a command, so a rule needs a
// known one and has to look at commands.
func TestValidateRejectsABadBuildSetting(t *testing.T) {
	for name, rule := range map[string]rules.FileRule{
		"unknown setting": {ApplyOn: []string{rules.FieldJobRun}, BuildSetting: "lint-failures"},
		"no commands":     {ApplyOn: []string{rules.FieldJobName}, BuildSetting: models.TestFailures},
	} {
		rule.ID, rule.Categories, rule.Regex = "x-rule", []string{"SCA"}, "x"
		err := rules.ValidateRulesForTest([]rules.FileRule{rule})
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), "buildSetting", name)
	}
}
