package buildfile

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/models"
	"github.com/stretchr/testify/assert"
)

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
	files := map[string]string{"pom.xml": pomFile(surefire("true")), "src/test/A.java": ""}
	match := func(command string) bool {
		return strings.HasPrefix(command, "go test") || strings.HasPrefix(command, "mvn")
	}
	for _, run := range []string{"OUT=$(go test ./...)\nmvn test", "echo \"`go test ./...`\"\nmvn test"} {
		got := New(testrepo.Write(t, files), nil).Check(models.TestFailures, "", run, match)
		assert.Empty(t, got.Verdict, run)
	}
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
	_, ok := New("", nil).read(fstest.MapFS{"pom.xml/x": {}}, "pom.xml")
	assert.False(t, ok)
}
