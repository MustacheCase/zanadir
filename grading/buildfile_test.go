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
	const surefire = `<project><build><plugins><plugin><artifactId>maven-surefire-plugin</artifactId>
<configuration><testFailureIgnore>true</testFailureIgnore></configuration></plugin></plugins></build></project>`
	for _, tt := range []struct {
		name, run, content string
		want               Verdict
	}{
		{"maven", "mvn -B verify", surefire, Advisory},
		{"no setting", "mvn -B verify", "<project></project>", Enforcing},
		{"another runner in the step", "mvn test && go test ./...", surefire, Enforcing},
		{"wrapped in make", "make check", surefire, Advisory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := testrepo.Write(t, map[string]string{
				".github/workflows/ci.yml": "on: pull_request\njobs:\n  ci:\n    steps:\n      - run: " + tt.run + "\n",
				"Makefile":                 "check:\n\tmvn test\n",
				"pom.xml":                  tt.content,
				"src/test/java/ATest.java": "",
			})
			artifacts := scanWithBuildFiles(t, dir)
			assert.Equal(t, tt.want, artifacts["Unit Tests"].Verdict)
		})
	}
}

func TestBuildFileSettingsSayWhy(t *testing.T) {
	dir := testrepo.Write(t, map[string]string{
		".github/workflows/ci.yml": "on: pull_request\njobs:\n  ci:\n    steps:\n      - run: mvn test\n",
		"pom.xml": "<project><properties><maven.test.failure.ignore>true</maven.test.failure.ignore>" +
			"</properties></project>",
		"src/test/java/ATest.java": "",
	})
	got := scanWithBuildFiles(t, dir)["Unit Tests"]
	assert.Equal(t, "pom.xml sets `<maven.test.failure.ignore>true</maven.test.failure.ignore>`, so test failures do not fail the build", got.Reason)
	assert.Equal(t, "remove `<maven.test.failure.ignore>true</maven.test.failure.ignore>` from pom.xml", got.Repair)
}

func scanWithBuildFiles(t *testing.T, dir string) map[string]Assessment {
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
	return ByCategory(findings, nil)
}

// A recipe that make runs in another directory reads that directory's POM, and
// a -D written apart from its property is still the command's own flag.
func TestBuildFileSettingsWhereTheCommandRuns(t *testing.T) {
	const quiet = "<project></project>"
	const ignoring = "<project><properties><maven.test.failure.ignore>true</maven.test.failure.ignore></properties></project>"
	for _, tt := range []struct {
		name, run, root, sub string
		want                 Verdict
	}{
		{"make -C, set there", "make -C sub check", quiet, ignoring, Advisory},
		{"make -C, set at the root", "make -C sub check", ignoring, quiet, Enforcing},
		{"make -C in a block", "|\n          make -C sub check\n", quiet, ignoring, Advisory},
		{"make through make -C", "make nested", ignoring, quiet, Enforcing},
		{"make -C beside another command", "make -C sub check && go vet ./...", ignoring, quiet, Enforcing},
		{"spaced flag", "mvn -D maven.test.failure.ignore=true test", quiet, quiet, Advisory},
		{"long flag", "mvn --define maven.test.failure.ignore test", quiet, quiet, Advisory},
		{"spaced flag turned off", "mvn -D maven.test.failure.ignore=false test", ignoring, quiet, Enforcing},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := testrepo.Write(t, map[string]string{
				".github/workflows/ci.yml": "on: pull_request\njobs:\n  ci:\n    steps:\n      - run: " + tt.run + "\n",
				"Makefile":                 "nested:\n\t$(MAKE) -C sub check\n",
				"sub/Makefile":             "check:\n\tmvn test\n",
				"pom.xml":                  tt.root,
				"sub/pom.xml":              tt.sub,
				"src/test/java/ATest.java": "",
			})
			assert.Equal(t, tt.want, scanWithBuildFiles(t, dir)["Unit Tests"].Verdict)
		})
	}
}
