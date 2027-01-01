package grading

import (
	"fmt"
	"testing"

	"github.com/MustacheCase/zanadir/parser"
	"github.com/stretchr/testify/assert"
)

func TestJenkinsGerritTriggers(t *testing.T) {
	cases := []struct {
		name     string
		triggers string
		command  string
		want     Verdict
	}{
		{"new patchset", "triggers { gerrit(triggerOnEvents: [patchsetCreated()]) }", "gitleaks detect --source .", Enforcing},
		{"without parentheses", "triggers { gerrit triggerOnEvents: [patchsetCreated()] }", "gitleaks detect --source .", Enforcing},
		{"with other settings", "triggers { cron 'H H * * *' gerrit(serverName: 'default', gerritProjects: [gerritProject(compareType: 'PLAIN', pattern: 'demo')], triggerOnEvents: [patchsetCreated(excludeDrafts: true),]) }", "gitleaks detect --source .", Enforcing},
		{"new patchset and merged", "triggers { gerrit(triggerOnEvents: [changeMerged(), patchsetCreated()]) }", "gitleaks detect --source .", Enforcing},
		{"merged only", "triggers { gerrit(triggerOnEvents: [changeMerged()]) }", "gitleaks detect --source .", Partial},
		{"ref updated", "triggers { gerrit(triggerOnEvents: [refUpdated()]) }", "gitleaks detect --source .", Partial},
		{"comment", "triggers { gerrit(triggerOnEvents: [commentAdded()]) }", "gitleaks detect --source .", Advisory},
		{"no trigger", "", "gitleaks detect --source .", Unknown},
		{"other trigger", "triggers { cron 'H H * * *' }", "gitleaks detect --source .", Unknown},
		{"dynamic events", "triggers { gerrit(triggerOnEvents: events) }", "gitleaks detect --source .", Unknown},
		{"no events", "triggers { gerrit(serverName: 'default') }", "gitleaks detect --source .", Unknown},
		{"empty events", "triggers { gerrit(triggerOnEvents: []) }", "gitleaks detect --source .", Unknown},
		{"unknown event", "triggers { gerrit(triggerOnEvents: [customEvent()]) }", "gitleaks detect --source .", Unknown},
		{"expression without parentheses", "triggers { gerrit triggerOnEvents: [patchsetCreated()] + extra }", "gitleaks detect --source .", Unknown},
		{"event expression", "triggers { gerrit(triggerOnEvents: [patchsetCreated()] + extra) }", "gitleaks detect --source .", Unknown},
		{"duplicate events", "triggers { gerrit(triggerOnEvents: [patchsetCreated()], triggerOnEvents: [changeMerged()]) }", "gitleaks detect --source .", Unknown},
		{"commented out", "// triggers { gerrit(triggerOnEvents: [patchsetCreated()]) }", "gitleaks detect --source .", Unknown},
		{"string", "description '''triggers { gerrit(triggerOnEvents: [patchsetCreated()]) }'''", "gitleaks detect --source .", Unknown},
		{"discarded exit status", "triggers { gerrit(triggerOnEvents: [patchsetCreated()]) }", "gitleaks detect --source . || true", Advisory},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := fmt.Sprintf("pipeline {\n agent any\n %s\n stages { stage('scan') { steps {\n sh '%s'\n } } }\n}", c.triggers, c.command)
			verdicts := gradeFile(t, parser.NewJenkinsParser(), "Jenkinsfile", file)
			assert.Equal(t, c.want, verdicts["Secrets Detection"])
		})
	}
}

func TestJenkinsGerritTriggerOnlyAtPipelineLevel(t *testing.T) {
	verdicts := gradeFile(t, parser.NewJenkinsParser(), "Jenkinsfile",
		"pipeline { stages { stage('scan') { triggers { gerrit(triggerOnEvents: [patchsetCreated()]) } steps { sh 'gitleaks detect --source .' } } } }")
	assert.Equal(t, Unknown, verdicts["Secrets Detection"])

	verdicts = gradeFile(t, parser.NewJenkinsParser(), "Jenkinsfile",
		"node { triggers { gerrit(triggerOnEvents: [patchsetCreated()]) } sh 'gitleaks detect --source .' }")
	assert.Equal(t, Unknown, verdicts["Secrets Detection"])
}
