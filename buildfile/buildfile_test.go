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

func TestGradleTestSettings(t *testing.T) {
	for _, tt := range []struct {
		name, script, want string
	}{
		{"test block", "test {\n    ignoreFailures = true\n}", "advisory"},
		{"one line", "test { ignoreFailures true }", "advisory"},
		{"brace on the next line", "test\n{\n    ignoreFailures = true\n}", "advisory"},
		{"qualified", "tasks.test.ignoreFailures = true", "advisory"},
		{"setter", "test { setIgnoreFailures(true) }", "advisory"},
		{"withType", "tasks.withType<Test> { ignoreFailures = true }", "advisory"},
		{"withType configureEach", "tasks.withType<Test>().configureEach {\n    ignoreFailures = true\n}", "advisory"},
		{"withType class", "tasks.withType(Test::class.java) { ignoreFailures = true }", "advisory"},
		{"groovy withType", "tasks.withType(Test).configureEach {\n    ignoreFailures = true\n}", "advisory"},
		{"named test", `tasks.named<Test>("test") { ignoreFailures = true }`, "advisory"},
		{"android unit tests", "android {\n testOptions {\n  unitTests.all {\n   ignoreFailures = true\n  }\n }\n}", "advisory"},
		{"closure parameter", "tasks.withType(Test) { Test t -> t.ignoreFailures = true }", "advisory"},
		{"after a string with a brace", "test {\n  exclude '**/{a,b}*' // }\n  ignoreFailures = true\n}", "advisory"},
		{"set back", "test {\n ignoreFailures = true\n ignoreFailures = false\n}", ""},
		{"false", "test { ignoreFailures = false }", ""},
		{"commented out", "test {\n // ignoreFailures = true\n /* ignoreFailures = true */\n}", ""},
		{"inside a string", `test { println "ignoreFailures = true" }`, ""},
		{"detekt", "detekt { ignoreFailures = true }", ""},
		{"checkstyle tasks", "tasks.withType<Checkstyle> { ignoreFailures = true }", ""},
		{"another test task", `tasks.register<Test>("integrationTest") { ignoreFailures = true }`, ""},
		{"test options", "testOptions { ignoreFailures = true }", ""},
		{"under an if", "test {\n if (project.hasProperty('sonar')) {\n  ignoreFailures = true\n }\n}", "unknown"},
		{"under a bare if", "test {\n if (sonar)\n  ignoreFailures = true\n}", "unknown"},
		{"an expression", "test { ignoreFailures = project.hasProperty('sonar') }", "unknown"},
		{"after multi-line strings", "def a = \"\"\"\n { \"\"\"\ndef b = 'it\\'s {'\ndef c = \"open {\ntest { ignoreFailures = true }", "advisory"},
		{"after an open multi-line string", "def a = '''\ntest { ignoreFailures = true }", ""},
		{"after an open comment", "/*\ntest { ignoreFailures = true }", ""},
		{"a last line comment", "test { ignoreFailures = true }\n// end", "advisory"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := check(t, models.TestFailures, "./gradlew test", map[string]string{
				"build.gradle":             tt.script,
				"src/test/java/ATest.java": "",
			})
			assert.Equal(t, tt.want, got.Verdict)
		})
	}
}

func TestAndroidLintSettings(t *testing.T) {
	for _, tt := range []struct {
		name, script, want string
	}{
		{"lint", "android {\n lint {\n  abortOnError = false\n }\n}", "advisory"},
		{"lintOptions", "android {\n lintOptions {\n  abortOnError false\n }\n}", "advisory"},
		{"kotlin lintOptions", "android { lintOptions { isAbortOnError = false } }", "advisory"},
		{"qualified", "android.lintOptions.abortOnError = false", "advisory"},
		{"true", "android { lint { abortOnError = true } }", ""},
		{"outside lint", "android { other { abortOnError = false } }", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := check(t, models.AndroidLint, "./gradlew lintDebug", map[string]string{
				"build.gradle":                     "plugins { id 'com.android.application' version '8.0' apply false }",
				"app/build.gradle":                 tt.script,
				"app/src/main/AndroidManifest.xml": "",
			})
			assert.Equal(t, tt.want, got.Verdict)
		})
	}
}

func TestGradleModules(t *testing.T) {
	const ignore = "tasks.withType<Test> { ignoreFailures = true }"
	files := func(root, a, b string) map[string]string {
		return map[string]string{
			"settings.gradle.kts":     "",
			"build.gradle.kts":        root,
			"a/build.gradle.kts":      a,
			"a/src/test/kotlin/A.kt":  "",
			"b/build.gradle.kts":      b,
			"b/src/test/kotlin/B.kt":  "",
			"samples/settings.gradle": "",
			"samples/build.gradle":    "test { ignoreFailures = true }",
		}
	}
	for _, tt := range []struct {
		name, run  string
		root, a, b string
		want       string
	}{
		{"one of two", "./gradlew test", "", ignore, "", "partial"},
		{"both", "./gradlew test", "", ignore, ignore, "advisory"},
		{"subprojects", "./gradlew test", "subprojects { " + ignore + " }", "", "", "advisory"},
		{"allprojects", "./gradlew build", "allprojects { " + ignore + " }", "", "", "advisory"},
		{"a module says otherwise", "./gradlew test", "subprojects { " + ignore + " }", "", "test { ignoreFailures = false }", "partial"},
		{"the root project alone", "./gradlew test", ignore, "", "", ""},
		{"only the ignoring module", "./gradlew :a:test", "", ignore, "", "advisory"},
		{"only the other module", "./gradlew :b:test", "", ignore, "", ""},
		{"an excluded task", "./gradlew -x test :b:check", "", ignore, "", ""},
		{"an unmapped project path", "./gradlew :c:test", "", ignore, ignore, ""},
		{"a second command that can fail", "./gradlew :a:test\n./gradlew :b:test", "", ignore, "", ""},
		{"from a module", "cd a && ../gradlew test", "", ignore, "", "advisory"},
		{"project dir", "./gradlew -p b test", "", ignore, "", ""},
		{"init script", "./gradlew -I ci.gradle test", "", ignore, ignore, ""},
		{"no tasks zanadir reads", "./gradlew assemble", "", ignore, ignore, ""},
		{"maven", "mvn test", "", ignore, ignore, ""},
		{"an unknown directory", "cd \"$DIR\" && ./gradlew test", "", ignore, ignore, ""},
		{"a directory left behind", "cd - && ./gradlew test", "", ignore, ignore, ""},
		{"a bare cd", "cd\n./gradlew test", "", ignore, ignore, ""},
		{"an absolute project dir", "./gradlew --project-dir=/opt/x test", "", ignore, ignore, ""},
		{"the same task twice", "./gradlew test\n./gradlew test", "", ignore, "", "partial"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := check(t, models.TestFailures, tt.run, files(tt.root, tt.a, tt.b))
			assert.Equal(t, tt.want, got.Verdict)
		})
	}

	got := check(t, models.TestFailures, "./gradlew test", files("", ignore, ""))
	assert.Equal(t, "a/build.gradle.kts sets `ignoreFailures = true`, so test failures in 1 of 2 modules do not fail the build", got.Reason)
	assert.Equal(t, "remove `ignoreFailures = true` from a/build.gradle.kts", got.Repair)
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

func TestMavenSettings(t *testing.T) {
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
		{"flag without a value", "mvn test -DskipITs", surefire("${skipITs}"), ""},
		{"flag on the command line", "mvn test -Dmaven.test.failure.ignore=true", "", ""},
		{"absolute file", "mvn -f /opt/pom.xml test", surefire("true"), ""},
		{"another file name", "mvn -f other.xml test", surefire("true"), ""},
		{"broken", "mvn test", "<build>", ""},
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
	dir := testrepo.Write(t, map[string]string{"build.gradle": "test { ignoreFailures = true }"})
	all := func(string) bool { return true }
	ignored := func(path string) bool { return path == filepath.Join(dir, "build.gradle") }
	assert.Equal(t, "advisory", New(dir, nil).Check(models.TestFailures, "", "gradle test", all).Verdict)
	assert.Empty(t, New(dir, ignored).Check(models.TestFailures, "", "gradle test", all).Verdict)
	for _, workingDirectory := range []string{"missing", "../..", "${{ matrix.dir }}"} {
		assert.Empty(t, New(dir, nil).Check(models.TestFailures, workingDirectory, "gradle test", all).Verdict, workingDirectory)
	}
}

func TestCheckCommands(t *testing.T) {
	files := map[string]string{
		"build.gradle":         "test { ignoreFailures = true }",
		"src/test/java/A.java": "",
	}
	match := func(command string) bool { return !strings.HasPrefix(command, "echo ") }
	for _, tt := range []struct {
		name, kind, run, want string
	}{
		{"assignment on its own line", models.TestFailures, "CI=true\n./gradlew test", "advisory"},
		{"unmatched command", models.TestFailures, "echo start\n./gradlew test", "advisory"},
		{"no matched command", models.TestFailures, "echo done", ""},
		{"another build tool", models.TestFailures, "make test", ""},
		{"lint with maven", models.AndroidLint, "mvn lint", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := New(testrepo.Write(t, files), nil).Check(tt.kind, "", tt.run, match)
			assert.Equal(t, tt.want, got.Verdict)
		})
	}
}

func TestCheckMissingRoot(t *testing.T) {
	all := func(string) bool { return true }
	missing := filepath.Join(t.TempDir(), "missing")
	assert.Empty(t, New(missing, nil).Check(models.TestFailures, "", "gradle test", all).Verdict)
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

func TestGradleUnterminatedString(t *testing.T) {
	got := check(t, models.TestFailures, "./gradlew test", map[string]string{
		"build.gradle":         "test { ignoreFailures = true }\ndef x = 'open",
		"src/test/java/A.java": "",
	})
	assert.Equal(t, "advisory", got.Verdict)
}

// Each build file is parsed once, however many steps ask about it.
func TestBuildFilesAreParsedOnce(t *testing.T) {
	for _, tt := range []struct{ file, run, content string }{
		{"build.gradle", "./gradlew test", "test { ignoreFailures = true }"},
		{"pom.xml", "mvn test", pomFile(surefire("true"))},
	} {
		dir := testrepo.Write(t, map[string]string{tt.file: tt.content, "src/test/java/A.java": ""})
		files := New(dir, nil)
		all := func(string) bool { return true }
		require.Equal(t, "advisory", files.Check(models.TestFailures, "", tt.run, all).Verdict, tt.file)
		require.NoError(t, os.WriteFile(filepath.Join(dir, tt.file), nil, 0o600))
		assert.Equal(t, "advisory", files.Check(models.TestFailures, "", tt.run, all).Verdict, tt.file)
	}
}
