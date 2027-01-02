package handler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustacheCase/zanadir/config"
	"github.com/MustacheCase/zanadir/grading"
	"github.com/MustacheCase/zanadir/output"
)

func TestDescribeSteps(t *testing.T) {
	var got output.Regression
	describeSteps(&got, []grading.Run{
		{Verdict: grading.Partial, Location: "a.yml", Command: "pytest", Repair: "one"},
		{Verdict: grading.Advisory, Location: "b.yml", Command: "pytest", Repair: "two"},
		{Verdict: grading.Partial, Location: "a.yml", Job: "unit", Repair: "one"},
	})
	assert.Equal(t, output.Regression{Now: "advisory", Location: "a.yml and b.yml", Steps: []string{"pytest", "unit"}}, got)
}

// A build file that lets one step's failures pass is reported for that step,
// while another step still enforces.
func TestCompareReadsBuildFilesForEachStep(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	checkout := func(pom string) string {
		dir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
		for name, content := range map[string]string{
			".github/workflows/ci.yml": "on: pull_request\njobs:\n  ci:\n    runs-on: x\n    steps:\n      - run: mvn -f a/pom.xml test\n      - run: mvn -f b/pom.xml test\n",
			"a/pom.xml":                pom,
			"b/pom.xml":                "<project/>\n",
		} {
			path := filepath.Join(dir, filepath.FromSlash(name))
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		}
		return dir
	}
	base := checkout("<project/>\n")
	head := checkout("<project><properties><maven.test.failure.ignore>true</maven.test.failure.ignore></properties></project>\n")

	var buf bytes.Buffer
	err = h.Execute(&config.Config{Dir: head, CompareDir: base, Compare: "main", Output: config.OutputTable, Out: &buf})
	assert.EqualError(t, err, "CI got worse than main in Unit Tests")
	assert.Contains(t, buf.String(), `in "mvn -f a/pom.xml test" was enforcing, now advisory`)
}
