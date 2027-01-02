package buildfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// check runs run against a repository of files, every command in it counted.
func check(t *testing.T, kind, run string, files map[string]string) models.BuildCheck {
	t.Helper()
	match := func(command string) bool { return !strings.HasPrefix(command, "cd ") }
	return New(testrepo.Write(t, files), nil).Check(kind, "", run, match)
}

func pomFile(body string) string {
	return `<?xml version="1.0" encoding="ISO-8859-1"?><project>` + body + `</project>`
}

func surefire(value string) string {
	return "<build><plugins><plugin><artifactId>maven-surefire-plugin</artifactId><configuration><testFailureIgnore>" +
		value + "</testFailureIgnore></configuration></plugin></plugins></build>"
}

func execution(id string) string {
	return "<build><plugins><plugin><artifactId>maven-surefire-plugin</artifactId><executions><execution><id>" + id +
		"</id><configuration><testFailureIgnore>true</testFailureIgnore></configuration></execution></executions></plugin></plugins></build>"
}

func conditional(body string) string {
	return "<profiles><profile><id>ci</id><activation><property><name>env.CI</name></property></activation>" + body + "</profile></profiles>"
}

func TestMavenSettings(t *testing.T) {
	const failsafe = "<plugin><artifactId>maven-failsafe-plugin</artifactId></plugin>"
	property := "<properties><maven.test.failure.ignore>true</maven.test.failure.ignore></properties>"
	for _, tt := range []struct {
		name, run, body, want string
	}{
		{"configuration", "mvn -B test", surefire("true"), "advisory"},
		{"managed", "./mvnw verify", "<build><pluginManagement><plugins><plugin><artifactId>maven-surefire-plugin</artifactId>" +
			"<configuration><testFailureIgnore>true</testFailureIgnore></configuration></plugin></plugins></pluginManagement></build>", "advisory"},
		{"property", "mvn test", property, "advisory"},
		{"property turned off", "mvn test -Dmaven.test.failure.ignore=false", property, ""},
		{"false", "mvn test", surefire("false"), ""},
		{"configuration beats property", "mvn test", property + surefire("false"), ""},
		{"placeholder", "mvn test", "<properties><skipIt>true</skipIt></properties>" + surefire("${skipIt}"), "advisory"},
		{"unresolved placeholder", "mvn test", surefire("${from.elsewhere}"), "unknown"},
		{"another plugin", "mvn verify", strings.Replace(surefire("true"), "surefire", "failsafe", 1), ""},
		{"commented out", "mvn test", "<!-- " + surefire("true") + " -->", ""},
		{"inactive profile", "mvn test", "<profiles><profile><id>ci</id>" + surefire("true") + "</profile></profiles>", ""},
		{"named profile", "mvn test -Pci", "<profiles><profile><id>ci</id>" + surefire("true") + "</profile></profiles>", "advisory"},
		{"default profile", "mvn test", "<profiles><profile><id>d</id><activation><activeByDefault>true</activeByDefault></activation>" + surefire("true") + "</profile></profiles>", "advisory"},
		{"conditional profile", "mvn test", "<profiles><profile><id>d</id><activation><jdk>17</jdk></activation>" + surefire("true") + "</profile></profiles>", "unknown"},
		{"no tests run", "mvn compile", surefire("true"), ""},
		{"profile option", "mvn test -P ci", "<profiles><profile><id>ci</id>" + surefire("true") + "</profile></profiles>", "advisory"},
		{"default execution", "mvn test", execution("default-test"), "advisory"},
		{"another execution", "mvn test", execution("flaky"), "unknown"},
		{"flag without a value", "mvn test -DskipITs", surefire("${skipITs}"), "advisory"},
		{"flag on the command line", "mvn test -Dmaven.test.failure.ignore=true", "", ""},
		{"absolute file", "mvn -f /opt/pom.xml test", surefire("true"), ""},
		{"another file name", "mvn -f other.xml test", surefire("true"), ""},
		{"broken", "mvn test", "<build>", ""},
		{"also make", "mvn -pl a -am test", surefire("true"), ""},
		{"also make dependents", "mvn -pl a --also-make-dependents test", surefire("true"), ""},
		{"resume from", "mvn -rf a test", surefire("true"), ""},
		{"resume from long", "mvn --resume-from=a test", surefire("true"), ""},
		{"another property on the command line", "mvn test -DignoreTests=true", surefire("${ignoreTests}"), "advisory"},
		{"another property turned off", "mvn test -DignoreTests=false", surefire("${ignoreTests}"), ""},
		{"flag in capitals", "mvn test -Dmaven.test.failure.ignore=TRUE", "", ""},
		{"integration tests not skipped", "mvn verify -DskipITs=false", strings.Replace(surefire("true"), "<plugins>", "<plugins>"+failsafe, 1), "unknown"},
		{"failsafe goals", "mvn package failsafe:integration-test failsafe:verify", strings.Replace(surefire("true"), "<plugins>", "<plugins>"+failsafe, 1), "unknown"},
		{"failsafe goal on the command line only", "mvn package failsafe:verify", surefire("true"), "unknown"},
		{"conditional profile turns it off", "mvn test", surefire("true") + conditional(surefire("false")), "unknown"},
		{"conditional profile agrees", "mvn test", surefire("true") + conditional(surefire("true")), "advisory"},
		{"conditional property turns it off", "mvn test", "<properties><skipIt>true</skipIt></properties>" + surefire("${skipIt}") +
			conditional("<properties><skipIt>false</skipIt></properties>"), "unknown"},
		{"spaced property", "mvn test -D ignoreTests=false", surefire("${ignoreTests}"), ""},
		{"long property", "mvn test --define ignoreTests=true", surefire("${ignoreTests}"), "advisory"},
		{"long property with equals", "mvn test --define=ignoreTests=false", surefire("${ignoreTests}"), ""},
		{"popd", "pushd sub\npopd\nmvn test", surefire("true"), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := check(t, models.TestFailures, tt.run, map[string]string{"pom.xml": pomFile(tt.body)})
			assert.Equal(t, tt.want, got.Verdict)
		})
	}
}

func TestMavenModules(t *testing.T) {
	const modules = "<modules><module>a</module><module>b</module></modules>"
	const parent = "<parent><artifactId>root</artifactId></parent>"
	files := func(root, a string) map[string]string {
		return map[string]string{
			"pom.xml":           pomFile("<artifactId>root</artifactId>" + modules + root),
			"a/pom.xml":         pomFile(parent + a),
			"a/src/test/A.java": "",
			"b/pom.xml":         pomFile(parent),
			"b/src/test/B.java": "",
			"examples/pom.xml":  pomFile(surefire("true")),
		}
	}
	for _, tt := range []struct {
		name, run, root, a, want string
	}{
		{"inherited", "mvn test", surefire("true"), "", "advisory"},
		{"one module", "mvn test", "", surefire("true"), "partial"},
		{"a module says otherwise", "mvn test", surefire("true"), surefire("false"), "partial"},
		{"selected", "mvn test -pl a", "", surefire("true"), "advisory"},
		{"not selected", "mvn test -pl b", "", surefire("true"), ""},
		{"file", "mvn -f a/pom.xml test", "", surefire("true"), "advisory"},
		{"an artifact id", "mvn test -pl :a", surefire("true"), "", ""},
		{"not a module", "mvn test", "", "", ""},
		{"inherited property", "mvn test", "<properties><maven.test.failure.ignore>true</maven.test.failure.ignore></properties>", "", "advisory"},
		{"listed twice", "mvn test", "<profiles><profile><id>d</id><activation><activeByDefault>true</activeByDefault></activation>" + modules + "</profile></profiles>", surefire("true"), "partial"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := check(t, models.TestFailures, tt.run, files(tt.root, tt.a))
			assert.Equal(t, tt.want, got.Verdict)
		})
	}
}

func TestCheckLeavesOutIgnoredAndMissingFiles(t *testing.T) {
	dir := testrepo.Write(t, map[string]string{"pom.xml": pomFile(surefire("true"))})
	all := func(string) bool { return true }
	ignored := func(path string) bool { return path == filepath.Join(dir, "pom.xml") }
	assert.Equal(t, "advisory", New(dir, nil).Check(models.TestFailures, "", "mvn test", all).Verdict)
	assert.Empty(t, New(dir, ignored).Check(models.TestFailures, "", "mvn test", all).Verdict)
	for _, workingDirectory := range []string{"missing", "../..", "${{ matrix.dir }}"} {
		assert.Empty(t, New(dir, nil).Check(models.TestFailures, workingDirectory, "mvn test", all).Verdict, workingDirectory)
	}
}

func TestCheckCommands(t *testing.T) {
	files := map[string]string{
		"pom.xml":              pomFile(surefire("true")),
		"src/test/java/A.java": "",
		"a/pom.xml":            pomFile(surefire("true")),
		"a/src/test/A.java":    "",
	}
	match := func(command string) bool {
		return !strings.HasPrefix(command, "echo ") && !strings.HasPrefix(command, "cd ")
	}
	for _, tt := range []struct {
		name, run, want string
	}{
		{"assignment on its own line", "CI=true\nmvn test", "advisory"},
		{"unmatched command", "echo start\nmvn test", "advisory"},
		{"no matched command", "echo done", ""},
		{"another build tool", "make test", ""},
		{"gradle", "./gradlew test", ""},
		{"from a module", "cd a && mvn test", "advisory"},
		{"an unknown directory", "cd \"$DIR\" && mvn test", ""},
		{"a directory left behind", "cd - && mvn test", ""},
		{"a bare cd", "cd\nmvn test", ""},
		{"the same command twice", "mvn test\nmvn test", "advisory"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := New(testrepo.Write(t, files), nil).Check(models.TestFailures, "", tt.run, match)
			assert.Equal(t, tt.want, got.Verdict)
		})
	}
}

func TestCheckMissingRoot(t *testing.T) {
	all := func(string) bool { return true }
	missing := filepath.Join(t.TempDir(), "missing")
	assert.Empty(t, New(missing, nil).Check(models.TestFailures, "", "mvn test", all).Verdict)
}

func TestMavenReason(t *testing.T) {
	got := check(t, models.TestFailures, "mvn test", map[string]string{
		"pom.xml":           pomFile("<modules><module>a</module><module>b</module></modules>"),
		"a/pom.xml":         pomFile(surefire("true")),
		"a/src/test/A.java": "",
		"b/pom.xml":         pomFile(""),
		"b/src/test/B.java": "",
	})
	assert.Equal(t, "a/pom.xml sets `<testFailureIgnore>true</testFailureIgnore>`, so test failures in 1 of 2 modules do not fail the build", got.Reason)
	assert.Equal(t, "remove `<testFailureIgnore>true</testFailureIgnore>` from a/pom.xml", got.Repair)
}

// Two files that set it are named by the first and counted.
func TestMavenReasonOfTwoFiles(t *testing.T) {
	got := check(t, models.TestFailures, "mvn test", map[string]string{
		"pom.xml":           pomFile("<modules><module>a</module><module>b</module></modules>"),
		"a/pom.xml":         pomFile(surefire("true")),
		"a/src/test/A.java": "",
		"b/pom.xml":         pomFile(surefire("true")),
		"b/src/test/B.java": "",
	})
	assert.Equal(t, "a/pom.xml and 1 more set `<testFailureIgnore>true</testFailureIgnore>`, so test failures do not fail the build", got.Reason)
	assert.Empty(t, got.Repair)
}

// A flag's value may follow "=".
func TestMavenOptionWithEquals(t *testing.T) {
	files := map[string]string{"a/pom.xml": pomFile(surefire("true")), "a/src/test/A.java": ""}
	assert.Equal(t, "advisory", check(t, models.TestFailures, "mvn --file=a/pom.xml test", files).Verdict)
}

func TestMavenMissingModule(t *testing.T) {
	got := check(t, models.TestFailures, "mvn test", map[string]string{
		"pom.xml":           pomFile("<modules><module>a</module><module>gone</module></modules>"),
		"a/pom.xml":         pomFile(surefire("true")),
		"a/src/test/A.java": "",
	})
	// What the unread module does cannot be told.
	assert.Equal(t, "unknown", got.Verdict)
}

// An execution that does not set testFailureIgnore changes nothing.
func TestMavenExecutionWithoutSetting(t *testing.T) {
	const build = "<build><plugins><plugin><artifactId>maven-surefire-plugin</artifactId>" +
		"<configuration><testFailureIgnore>true</testFailureIgnore></configuration>" +
		"<executions><execution><id>flaky</id></execution></executions></plugin></plugins></build>"
	got := check(t, models.TestFailures, "mvn test", map[string]string{
		"pom.xml":              pomFile(build),
		"src/test/java/A.java": "",
	})
	assert.Equal(t, "advisory", got.Verdict)
}

// Each build file is parsed once, however many steps ask about it.
func TestBuildFilesAreParsedOnce(t *testing.T) {
	dir := testrepo.Write(t, map[string]string{"pom.xml": pomFile(surefire("true")), "src/test/java/A.java": ""})
	files := New(dir, nil)
	all := func(string) bool { return true }
	require.Equal(t, "advisory", files.Check(models.TestFailures, "", "mvn test", all).Verdict)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pom.xml"), nil, 0o600))
	assert.Equal(t, "advisory", files.Check(models.TestFailures, "", "mvn test", all).Verdict)
}

func TestMavenUnreadableModule(t *testing.T) {
	const modules = "<modules><module>a</module><module>b</module></modules>"
	for _, tt := range []struct{ name, root, a, want string }{
		{"beside one that fails", modules, pomFile(""), ""},
		{"alone", modules, "", ""},
		{"beside a conditional one and one that fails", "<modules><module>a</module><module>b</module><module>c</module></modules>",
			pomFile(conditional(surefire("true"))), ""},
		{"beside one that ignores", modules, pomFile(surefire("true")), "unknown"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{"pom.xml": pomFile(tt.root), "b/pom.xml": "<project>", "c/pom.xml": pomFile("")}
			if tt.a != "" {
				files["a/pom.xml"] = tt.a
			}
			assert.Equal(t, tt.want, check(t, models.TestFailures, "mvn test", files).Verdict)
		})
	}
}

// A module inherits what its parent's conditional profile may change, and its
// own configuration still comes first.
func TestMavenInheritedConditionalProfile(t *testing.T) {
	root := pomFile("<artifactId>root</artifactId><modules><module>a</module></modules>" + conditional(surefire("true")))
	for _, tt := range []struct{ name, body, want string }{
		{"inherited", "", "unknown"},
		{"overridden", surefire("false"), ""},
	} {
		got := check(t, models.TestFailures, "mvn test", map[string]string{
			"pom.xml":           root,
			"a/pom.xml":         pomFile("<parent><artifactId>root</artifactId></parent>" + tt.body),
			"a/src/test/A.java": "",
		})
		assert.Equal(t, tt.want, got.Verdict, tt.name)
	}
}
