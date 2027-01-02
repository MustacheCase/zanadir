package grading

import (
	"testing"

	"github.com/MustacheCase/zanadir/buildfile"
	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/matcher"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/rules"
	"github.com/MustacheCase/zanadir/scanner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Build files can stop a check failing the build (#856): the real parser and
// catalogue over a workflow and the build files it runs.
func TestBuildFileSettingsWeakenTheirOwnTool(t *testing.T) {
	const (
		lint     = "android { lint { abortOnError = false } }"
		tests    = "test { ignoreFailures = true }"
		surefire = `<project><build><plugins><plugin><artifactId>maven-surefire-plugin</artifactId>
<configuration><testFailureIgnore>true</testFailureIgnore></configuration></plugin></plugins></build></project>`
	)
	for _, tt := range []struct {
		name, run, file, content, category string
		want                               Verdict
	}{
		{"lint", "./gradlew lintDebug", "build.gradle.kts", lint, "Linter", Advisory},
		{"lint ignores test settings", "./gradlew lintDebug", "build.gradle", "android {}\n" + tests, "Linter", Enforcing},
		{"gradle tests", "./gradlew test", "build.gradle", tests, "Unit Tests", Advisory},
		{"tests ignore lint settings", "./gradlew test", "build.gradle", lint, "Unit Tests", Enforcing},
		{"maven", "mvn -B verify", "pom.xml", surefire, "Unit Tests", Advisory},
		{"another runner in the step", "./gradlew test && go test ./...", "build.gradle", tests, "Unit Tests", Enforcing},
		{"wrapped in make", "make check", "build.gradle", tests, "Unit Tests", Advisory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := testrepo.Write(t, map[string]string{
				".github/workflows/ci.yml": "on: pull_request\njobs:\n  ci:\n    steps:\n      - run: " + tt.run + "\n",
				"Makefile":                 "check:\n\t./gradlew test\n",
				tt.file:                    tt.content,
				"src/test/java/ATest.java": "",
			})
			artifacts := scanWithBuildFiles(t, dir)
			assert.Equal(t, tt.want, artifacts[tt.category].Verdict)
		})
	}
}

func TestBuildFileSettingsSayWhy(t *testing.T) {
	dir := testrepo.Write(t, map[string]string{
		".github/workflows/ci.yml": "on: pull_request\njobs:\n  ci:\n    steps:\n      - run: ./gradlew lint\n",
		"build.gradle":             "android { lintOptions { abortOnError false } }",
		"src/main/A.java":          "",
	})
	got := scanWithBuildFiles(t, dir)["Linter"]
	assert.Equal(t, "build.gradle sets `abortOnError false`, so lint errors do not fail the build", got.Reason)
	assert.Equal(t, "remove `abortOnError false` from build.gradle", got.Repair)
}

// Every step graded on its own, as compare reads them, sees the build files too.
func TestBuildFileSettingsReachRuns(t *testing.T) {
	dir := testrepo.Write(t, map[string]string{
		".github/workflows/ci.yml": "on: pull_request\njobs:\n  ci:\n    steps:\n      - run: ./gradlew test\n",
		"build.gradle":             "test { ignoreFailures = true }",
		"src/test/java/ATest.java": "",
	})
	runs := Runs(findingsWithBuildFiles(t, dir), nil)
	require.Len(t, runs, 1)
	assert.Equal(t, Advisory, runs[0].Verdict)
}

func scanWithBuildFiles(t *testing.T, dir string) map[string]Assessment {
	t.Helper()
	return ByCategory(findingsWithBuildFiles(t, dir), nil)
}

func findingsWithBuildFiles(t *testing.T, dir string) []*matcher.Finding {
	t.Helper()
	artifacts, err := scanner.NewRepositoryScanner().Scan(dir)
	require.NoError(t, err)
	for _, a := range artifacts {
		a.BuildFiles = buildfile.New(dir, nil)
	}
	rs, err := rules.NewRulesService()
	require.NoError(t, err)
	var findings []*matcher.Finding
	for _, c := range models.CategoryTitles {
		findings = append(findings, matcher.NewMatchService().Match(artifacts, rs.GetCategoryRules(c))...)
	}
	return findings
}
