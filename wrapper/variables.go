package wrapper

import (
	"regexp"
	"slices"
	"strings"
)

// maxCandidates bounds how many values a use is expanded to, so a script that
// assigns a variable in many branches cannot blow up the expansion.
const maxCandidates = 8

var (
	// literalAssign matches a command that only sets a variable to a literal:
	// NAME=(a b c) for an array, or NAME=value for a scalar.
	literalAssign = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=(?:\(([^()$` + "`" + `]*)\)|("[^"$` + "`" + `]*"|'[^'$` + "`" + `]*'|[^\s"'$` + "`" + `()]+))$`)
	// variableRef matches a use of a variable: ${NAME}, ${NAME[@]} or
	// ${NAME[*]}, with the double quotes an array is usually given in, or $NAME.
	variableRef = regexp.MustCompile(`"?\$\{([A-Za-z_][A-Za-z0-9_]*)(?:\[[@*]\])?\}"?|\$([A-Za-z_][A-Za-z0-9_]*)`)
	// blockOpen and blockClose are the keywords that begin and end a block
	// whose commands may not run.
	blockOpen  = map[string]bool{"if": true, "while": true, "until": true, "for": true, "select": true, "case": true}
	blockClose = map[string]bool{"fi": true, "done": true, "esac": true}
	// branchWords begin a command of a branch, such as "then NAME=value".
	branchWords = map[string]bool{"then": true, "else": true, "elif": true, "do": true}
)

// varState is what a script's commands are known to set a variable to. values
// holds each value it may have. unknown is set once it is written by something
// other than a literal, after which a use of it is not expanded.
type varState struct {
	values  []string
	unknown bool
}

// scriptVars follows the variables of one script in the order its commands run.
// A variable is only tracked once a literal assignment sets it, so a use of a
// variable the script never sets is left as it is.
type scriptVars struct {
	vars  map[string]*varState
	depth int
}

func newScriptVars() *scriptVars {
	return &scriptVars{vars: map[string]*varState{}}
}

// assign reports whether command only sets a variable to a literal, which runs
// nothing, and records the value. A literal in a branch of a block may or may
// not be the one that runs, so it adds to the values of the variable rather
// than replacing them.
func (s *scriptVars) assign(command string) bool {
	text := strings.TrimSpace(command)
	conditional := s.depth > 0
	if words := strings.Fields(text); len(words) > 0 && branchWords[words[0]] {
		conditional = true
		text = strings.TrimSpace(strings.TrimPrefix(text, words[0]))
	}
	m := literalAssign.FindStringSubmatch(text)
	if m == nil {
		return false
	}
	name, value := m[1], m[3]
	if value == "" {
		// An array: its words, joined, stand in for "${NAME[@]}".
		value = strings.Join(strings.Fields(m[2]), " ")
	} else if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}
	state := s.vars[name]
	switch {
	case state == nil:
		s.vars[name] = &varState{values: []string{value}}
	case !conditional:
		state.values = []string{value}
		state.unknown = false
	case !slices.Contains(state.values, value):
		state.values = append(state.values, value)
	}
	return true
}

// open tracks the blocks a command begins and ends, so that an assignment
// inside one is read as conditional.
func (s *scriptVars) open(command string) {
	words := strings.Fields(command)
	if len(words) == 0 {
		return
	}
	switch {
	case blockOpen[words[0]]:
		s.depth++
	case blockClose[words[0]] && s.depth > 0:
		s.depth--
	}
}

// write marks the variables that command writes without a literal as unknown.
// Any bare mention of a variable is taken as a write, such as "read NAME",
// "for NAME in", "export NAME", "NAME+=(x)" or "printf -v NAME", so a
// use after it is not expanded. A use, "$NAME" or "${NAME}", is not a write.
func (s *scriptVars) write(command string) {
	for name, state := range s.vars {
		mention := regexp.MustCompile(`(?:^|[^$A-Za-z0-9_{])` + regexp.QuoteMeta(name) + `(?:[^A-Za-z0-9_]|$)`)
		if mention.MatchString(command) {
			state.unknown = true
		}
	}
}

// expand returns the commands command may stand for once the variables it uses
// are replaced by their values: one for each combination of values. A use of a
// variable that is not known is left as it is.
func (s *scriptVars) expand(command string) []string {
	candidates := []string{command}
	seen := map[string]bool{}
	for _, m := range variableRef.FindAllStringSubmatch(command, -1) {
		name := m[1] + m[2]
		if seen[name] {
			continue
		}
		seen[name] = true
		state := s.vars[name]
		if state == nil || state.unknown {
			continue
		}
		var next []string
		for _, c := range candidates {
			for _, value := range state.values {
				next = append(next, replaceVar(c, name, value))
			}
		}
		if len(next) > maxCandidates {
			return []string{command}
		}
		candidates = next
	}
	return candidates
}

// replaceVar replaces the uses of the variable name in command with value.
func replaceVar(command, name, value string) string {
	return variableRef.ReplaceAllStringFunc(command, func(ref string) string {
		m := variableRef.FindStringSubmatch(ref)
		if m[1]+m[2] == name {
			return value
		}
		return ref
	})
}
