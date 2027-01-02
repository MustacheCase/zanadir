package handler

import (
	"testing"

	"github.com/stretchr/testify/assert"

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
