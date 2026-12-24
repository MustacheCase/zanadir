package wrapper

import (
	"regexp"
	"slices"
	"strings"
)

// maxCandidates bounds how many commands one use of a variable expands to.
const maxCandidates = 8

var (
	// NAME=(a b c) or NAME=value, with nothing that runs.
	literalAssign = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=(?:\(([^()$` + "`" + `]*)\)|("[^"$` + "`" + `]*"|'[^'$` + "`" + `]*'|[^\s"'$` + "`" + `()]+))$`)
	// "${NAME[@]}", ${NAME[*]}, ${NAME} or $NAME.
	variableRef = regexp.MustCompile(`"?\$\{([A-Za-z_][A-Za-z0-9_]*)(?:\[[@*]\])?\}"?|\$([A-Za-z_][A-Za-z0-9_]*)`)
	blockOpen   = map[string]bool{"if": true, "while": true, "until": true, "for": true, "select": true, "case": true}
	blockClose  = map[string]bool{"fi": true, "done": true, "esac": true}
	branchWords = map[string]bool{"then": true, "else": true, "elif": true, "do": true}
)

// varState holds every literal a variable may have. Once anything else writes
// it, it is unknown and no longer expanded.
type varState struct {
	values  []string
	unknown bool
	mention *regexp.Regexp
}

// scriptVars tracks only variables a literal assignment in the script sets.
type scriptVars struct {
	vars  map[string]*varState
	depth int
}

func newScriptVars() *scriptVars {
	return &scriptVars{vars: map[string]*varState{}}
}

// assign records a literal assignment. One in a block, or after && or ||, may
// not run, so it adds a value instead of replacing them.
func (s *scriptVars) assign(command string, chained bool) bool {
	text := strings.TrimSpace(command)
	conditional := s.depth > 0 || chained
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
		value = strings.Join(strings.Fields(m[2]), " ")
	} else if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}
	state := s.vars[name]
	switch {
	case state == nil:
		mention := regexp.MustCompile(`(?:^|[^$A-Za-z0-9_{])` + regexp.QuoteMeta(name) + `(?:[^A-Za-z0-9_]|$)`)
		s.vars[name] = &varState{values: []string{value}, mention: mention}
	case !conditional:
		state.values = []string{value}
		state.unknown = false
	case !slices.Contains(state.values, value):
		state.values = append(state.values, value)
	}
	return true
}

func (s *scriptVars) open(command string) {
	if words := strings.Fields(command); len(words) > 0 {
		switch {
		case blockOpen[words[0]]:
			s.depth++
		case blockClose[words[0]] && s.depth > 0:
			s.depth--
		}
	}
}

// write takes any bare mention of a variable ("read NAME", "NAME+=(x)",
// "printf -v NAME") as a write that makes it unknown.
func (s *scriptVars) write(command string) {
	for _, state := range s.vars {
		if state.mention.MatchString(command) {
			state.unknown = true
		}
	}
}

// expand returns command with each combination of its known variables' values.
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

func replaceVar(command, name, value string) string {
	// "$NAME" with one word as its value is read as that word, so the program
	// name is not left in quotes, which shell.Words would keep.
	if value != "" && !strings.ContainsAny(value, " \t") {
		command = strings.ReplaceAll(command, `"$`+name+`"`, value)
	}
	return variableRef.ReplaceAllStringFunc(command, func(ref string) string {
		m := variableRef.FindStringSubmatch(ref)
		if m[1]+m[2] == name {
			return value
		}
		return ref
	})
}
