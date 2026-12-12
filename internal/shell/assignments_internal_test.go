package shell

import "testing"

func TestOnlyAssignments(t *testing.T) {
	cases := []struct {
		rhs  string
		want bool
	}{
		{"", false},
		{"   ", false},
		{"failed=1", true},
		{"FAILED+=1", true},
		{"failed=1; other=2", true},
		{"failed=1 ;  other=2 ", true},
		{"failed=(a b c)", true},
		{"failed=(a b) ; ok=1", true},
		{"failed=1 rm -rf", false},
		{"echo done", false},
		{"failed=1;", true},
		{"failed=1;;ok=2", true},
	}
	for _, c := range cases {
		if got := onlyAssignments(c.rhs); got != c.want {
			t.Errorf("onlyAssignments(%q) = %v, want %v", c.rhs, got, c.want)
		}
	}
}
