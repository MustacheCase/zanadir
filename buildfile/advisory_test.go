package buildfile

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/models"
	"github.com/stretchr/testify/assert"
)

// Each of these builds can still fail, so none may be called advisory.
func TestGradleNotAdvisory(t *testing.T) {
	const set = "ignoreFailures = true"
	for name, script := range map[string]string{
		"closure in a condition":   "test {\n if (gradle.startParameter.taskNames.any { it.contains(\"sonar\") }) {\n  " + set + "\n }\n}",
		"condition over two lines": "test {\n if (a ||\n  b) {\n  " + set + "\n }\n}",
		"let":                      "test {\n findProperty(\"x\")?.let { " + set + " }\n}",
		"plugin callback":          "plugins.withId(\"org.sonarqube\") {\n test { " + set + " }\n}",
		"catch":                    "test {\n try {\n } catch (e) {\n  " + set + "\n }\n}",
		"uncalled closure":         "test {\n def lax = {\n  " + set + "\n }\n}",
		"set only under an if":     "test {\n " + set + "\n if (ci) { ignoreFailures = false }\n}",
	} {
		t.Run(name, func(t *testing.T) {
			got := check(t, models.TestFailures, "./gradlew test", map[string]string{"build.gradle": script, "src/test/A.java": ""})
			assert.Equal(t, "unknown", got.Verdict)
		})
	}
}

func TestGradleOtherTestTasks(t *testing.T) {
	const custom = "test { ignoreFailures = true }\ntasks.register<Test>(\"integrationTest\") { }"
	for _, tt := range []struct{ run, script, want string }{
		{"./gradlew check", custom, "unknown"},
		{"./gradlew test", custom, "advisory"},
		{"./gradlew test integrationTest", "test { ignoreFailures = true }", "unknown"},
		{"./gradlew test integrationTest", "tasks.withType<Test> { ignoreFailures = true }", "advisory"},
		{"./gradlew test", `test { println("set ignoreFailures = true to skip") }`, ""},
	} {
		got := check(t, models.TestFailures, tt.run, map[string]string{"build.gradle": tt.script, "src/test/A.java": ""})
		assert.Equal(t, tt.want, got.Verdict, tt.run+" "+tt.script)
	}
}

func TestGradleWhichModulesCount(t *testing.T) {
	const ignore = "tasks.withType<Test> { ignoreFailures = true }"
	for _, tt := range []struct {
		name, want string
		files      map[string]string
	}{
		{"an included module named tests", "partial", map[string]string{
			"settings.gradle": "include ':a', ':tests'", "a/build.gradle": ignore, "a/src/test/A.java": "",
			"tests/build.gradle": "", "tests/src/test/B.java": "",
		}},
		{"a directory the settings leave out", "advisory", map[string]string{
			"settings.gradle": `include("a")`, "a/build.gradle": ignore, "a/src/test/A.java": "",
			"examples/demo/build.gradle": "", "examples/demo/src/test/B.java": "",
		}},
		{"a conditional include is not trusted", "partial", map[string]string{
			"settings.gradle": "include 'a'\nif (x) { include 'b' }", "a/build.gradle": ignore, "a/src/test/A.java": "",
			"b/build.gradle": "", "b/src/test/B.java": "",
		}},
		{"a custom source layout", "partial", map[string]string{
			"settings.gradle": "", "a/build.gradle": ignore, "a/src/test/A.java": "",
			"b/build.gradle": "sourceSets { test { java.srcDirs = ['t'] } }", "b/t/B.java": "",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, check(t, models.TestFailures, "./gradlew test", tt.files).Verdict)
		})
	}
}

func TestAndroidModuleBehindAConventionPlugin(t *testing.T) {
	got := check(t, models.AndroidLint, "./gradlew lint", map[string]string{
		"settings.gradle":  "include 'app', 'lib'",
		"app/build.gradle": "android { lint { abortOnError = false } }", "app/src/main/AndroidManifest.xml": "",
		"lib/build.gradle": "plugins { id 'my.convention' }", "lib/src/main/AndroidManifest.xml": "",
	})
	assert.Equal(t, "partial", got.Verdict)
}

func TestGradleDeeplyNestedFile(t *testing.T) {
	script := strings.Repeat("{\n", 30000) + strings.Repeat("a;\n", 30000)
	assert.Nil(t, statements(script))
	got := check(t, models.TestFailures, "./gradlew test", map[string]string{"build.gradle": script, "src/test/A.java": ""})
	assert.Empty(t, got.Verdict)
}

func TestMavenNotAdvisory(t *testing.T) {
	const failsafe = "<plugin><artifactId>maven-failsafe-plugin</artifactId></plugin>"
	withFailsafe := strings.Replace(surefire("true"), "<plugins>", "<plugins>"+failsafe, 1)
	override := "<build><plugins><plugin><artifactId>maven-surefire-plugin</artifactId><configuration><testFailureIgnore>true</testFailureIgnore></configuration>" +
		"<executions><execution><id>%s</id><configuration><testFailureIgnore>false</testFailureIgnore></configuration></execution></executions></plugin></plugins></build>"
	for _, tt := range []struct{ name, run, body, want string }{
		{"failsafe", "mvn verify", withFailsafe, "unknown"},
		{"failsafe not reached", "mvn test", withFailsafe, "advisory"},
		{"failsafe skipped", "mvn verify -DskipITs", withFailsafe, "advisory"},
		{"default-test says false", "mvn test", strings.Replace(override, "%s", "default-test", 1), ""},
		{"another execution says false", "mvn test", strings.Replace(override, "%s", "strict", 1), "unknown"},
	} {
		got := check(t, models.TestFailures, tt.run, map[string]string{"pom.xml": pomFile(tt.body), "src/test/A.java": ""})
		assert.Equal(t, tt.want, got.Verdict, tt.name)
	}
}

func TestMavenModuleWithAnotherParent(t *testing.T) {
	got := check(t, models.TestFailures, "mvn test", map[string]string{
		"pom.xml":           pomFile("<artifactId>root</artifactId><modules><module>a</module></modules>" + surefire("true")),
		"a/pom.xml":         pomFile("<parent><artifactId>spring-boot-starter-parent</artifactId></parent>"),
		"a/src/test/A.java": "",
	})
	assert.Empty(t, got.Verdict)
}

func TestCheckInsideASubstitution(t *testing.T) {
	files := map[string]string{"build.gradle": "test { ignoreFailures = true }", "src/test/A.java": ""}
	match := func(command string) bool {
		return strings.HasPrefix(command, "go test") || strings.HasPrefix(command, "./gradlew")
	}
	for _, run := range []string{"OUT=$(go test ./...)\n./gradlew test", "echo \"`go test ./...`\"\n./gradlew test"} {
		got := New(testrepo.Write(t, files), nil).Check(models.TestFailures, "", run, match)
		assert.Empty(t, got.Verdict, run)
	}
}

func TestGradleSettingsThatCannotBeReadWhole(t *testing.T) {
	const ignore = "tasks.withType<Test> { ignoreFailures = true }"
	// Each falls back to every directory, so b counts too.
	for _, settings := range []string{
		"include 'a'\nproject(':a').projectDir = file('a')",
		"include 'a'\napply from: 'more.gradle'",
		"println 'include b'\ninclude 'a'",
	} {
		got := check(t, models.TestFailures, "./gradlew test", map[string]string{
			"settings.gradle": settings, "a/build.gradle": ignore, "a/src/test/A.java": "",
			"b/build.gradle": "", "b/src/test/B.java": "",
		})
		want := "partial"
		if strings.HasPrefix(settings, "println") {
			want = "advisory"
		}
		assert.Equal(t, want, got.Verdict, settings)
	}
}

func TestGradleTestTaskDeclaredAtTheRoot(t *testing.T) {
	got := check(t, models.TestFailures, "./gradlew check", map[string]string{
		"settings.gradle":   "include 'a'",
		"build.gradle":      "subprojects { tasks.register<Test>(\"integrationTest\") {} }",
		"a/build.gradle":    "test { ignoreFailures = true }",
		"a/src/test/A.java": "",
	})
	assert.Equal(t, "unknown", got.Verdict)
}

func TestGradleCheckWithNoOtherTestTask(t *testing.T) {
	got := check(t, models.TestFailures, "./gradlew check", map[string]string{"build.gradle": "test { ignoreFailures = true }", "src/test/A.java": ""})
	assert.Equal(t, "advisory", got.Verdict)
}

func TestMavenFailsafeSetting(t *testing.T) {
	const property = "<properties><maven.test.failure.ignore>true</maven.test.failure.ignore></properties>"
	build := func(failsafe string) string {
		return strings.Replace(surefire("true"), "<plugins>", "<plugins><plugin><artifactId>maven-failsafe-plugin</artifactId>"+failsafe+"</plugin>", 1)
	}
	for _, tt := range []struct{ run, body, want string }{
		{"mvn verify", build("<configuration><testFailureIgnore>true</testFailureIgnore></configuration>"), "advisory"},
		{"mvn verify", property + build(""), "advisory"},
		{"mvn verify -Dmaven.test.failure.ignore=false", build(""), "unknown"},
	} {
		got := check(t, models.TestFailures, tt.run, map[string]string{"pom.xml": pomFile(tt.body), "src/test/A.java": ""})
		assert.Equal(t, tt.want, got.Verdict, tt.run+tt.body)
	}
}

func TestUnreadableBuildFile(t *testing.T) {
	// A directory where the file should be opens but cannot be read.
	_, ok := New("", nil).read(fstest.MapFS{"build.gradle/x": {}}, "build.gradle")
	assert.False(t, ok)
}
