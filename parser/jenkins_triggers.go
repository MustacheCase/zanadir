package parser

import (
	"github.com/MustacheCase/zanadir/models"
)

// jenkinsTriggers reads the Gerrit trigger declared directly in a declarative
// pipeline's triggers block. Triggers configured on the Jenkins job are not
// visible in the file.
func jenkinsTriggers(tokens []groovyToken) []models.Trigger {
	var result []models.Trigger
	depth := 0
	inPipeline := false
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		member := i > 0 && tokens[i-1].is(".")
		switch {
		case t.is("{"):
			depth++
		case t.is("}"):
			depth--
			if depth <= 0 {
				inPipeline = false
			}
		case depth == 0 && t.is("pipeline") && !member && i+1 < len(tokens) && tokens[i+1].is("{"):
			inPipeline = true
		case inPipeline && depth == 1 && t.is("triggers") && !member && i+1 < len(tokens) && tokens[i+1].is("{"):
			end := matchingToken(tokens, i+1)
			if end < 0 {
				return nil
			}
			r := &jenkinsTriggerReader{ts: tokens[i+2 : end]}
			triggers, ok := r.block()
			if !ok {
				return nil
			}
			result = append(result, triggers...)
			i = end
		}
	}
	return result
}

func matchingToken(tokens []groovyToken, start int) int {
	var stack []string
	closing := map[string]string{"(": ")", "[": "]", "{": "}"}
	for i := start; i < len(tokens); i++ {
		t := tokens[i]
		if t.kind != groovyPunct {
			continue
		}
		if c, ok := closing[t.text]; ok {
			stack = append(stack, c)
		} else if t.text == ")" || t.text == "]" || t.text == "}" {
			if len(stack) == 0 || stack[len(stack)-1] != t.text {
				return -1
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return i
			}
		}
	}
	return -1
}

type jenkinsTriggerReader struct {
	ts []groovyToken
	i  int
}

func (r *jenkinsTriggerReader) at(offset int) groovyToken {
	if j := r.i + offset; j >= 0 && j < len(r.ts) {
		return r.ts[j]
	}
	return groovyToken{}
}

func (r *jenkinsTriggerReader) take(text string) bool {
	if r.i < len(r.ts) && r.ts[r.i].is(text) {
		r.i++
		return true
	}
	return false
}

func (r *jenkinsTriggerReader) block() ([]models.Trigger, bool) {
	var result []models.Trigger
	found := false
	for r.i < len(r.ts) {
		t := r.at(0)
		switch {
		case t.is("gerrit"):
			if found || (r.i > 0 && r.ts[r.i-1].is(".")) {
				return nil, false
			}
			found = true
			r.i++
			triggers, ok := r.gerrit()
			if !ok {
				return nil, false
			}
			result = append(result, triggers...)
		case t.is("(") || t.is("[") || t.is("{"):
			end := matchingToken(r.ts, r.i)
			if end < 0 {
				return nil, false
			}
			r.i = end + 1
		default:
			r.i++
		}
	}
	return result, true
}

// Events of the Jenkins Gerrit Trigger plugin that do not run on every new
// patchset before it is merged.
var otherGerritEvents = map[string]string{
	"changeMerged":         "push",
	"refUpdated":           "push",
	"changeAbandoned":      "gerrit_other",
	"changeRestored":       "gerrit_other",
	"commentAdded":         "gerrit_other",
	"commentAddedContains": "gerrit_other",
	"draftPublished":       "gerrit_other",
	"hashtagsChanged":      "gerrit_other",
	"privateStateChanged":  "gerrit_other",
	"rerunCheck":           "gerrit_other",
	"topicChanged":         "gerrit_other",
	"wipStateChanged":      "gerrit_other",
}

func (r *jenkinsTriggerReader) gerrit() ([]models.Trigger, bool) {
	parens := r.take("(")
	seen := map[string]bool{}
	var events []models.Trigger
	for r.i < len(r.ts) {
		key := r.at(0)
		if key.kind != groovyIdent || !r.at(1).is(":") {
			break
		}
		if seen[key.text] {
			return nil, false
		}
		seen[key.text] = true
		r.i += 2

		if key.text == "triggerOnEvents" {
			var ok bool
			events, ok = r.events()
			if !ok {
				return nil, false
			}
		} else if !r.skipValue(parens) {
			return nil, false
		}
		if !r.take(",") {
			break
		}
	}
	if parens {
		if !r.take(")") {
			return nil, false
		}
	} else if r.i < len(r.ts) && r.at(0).kind != groovyIdent {
		// An operator continuing the last value makes the expression unreadable.
		return nil, false
	}
	return events, len(events) > 0
}

func (r *jenkinsTriggerReader) skipValue(parens bool) bool {
	if parens {
		start := r.i
		for r.i < len(r.ts) && !r.at(0).is(",") && !r.at(0).is(")") {
			if r.at(0).is("(") || r.at(0).is("[") || r.at(0).is("{") {
				end := matchingToken(r.ts, r.i)
				if end < 0 {
					return false
				}
				r.i = end + 1
			} else {
				r.i++
			}
		}
		return r.i > start
	}

	// Without parentheses, a value is a literal, a variable or a call.
	t := r.at(0)
	switch {
	case t.is("(") || t.is("[") || t.is("{"):
		end := matchingToken(r.ts, r.i)
		if end < 0 {
			return false
		}
		r.i = end + 1
		return true
	case t.kind == groovyString:
		r.i++
		return true
	case t.kind == groovyIdent:
		r.i++
		for r.at(0).is(".") && r.at(1).kind == groovyIdent {
			r.i += 2
			if r.at(0).is("(") {
				break
			}
		}
		if r.at(0).is("(") {
			end := matchingToken(r.ts, r.i)
			if end < 0 {
				return false
			}
			r.i = end + 1
		}
		return true
	}
	return false
}

func (r *jenkinsTriggerReader) events() ([]models.Trigger, bool) {
	if !r.take("[") {
		return nil, false
	}
	var events []models.Trigger
	for r.i < len(r.ts) {
		t := r.at(0)
		if t.kind != groovyIdent {
			return nil, false
		}
		r.i++
		if !r.at(0).is("(") {
			return nil, false
		}
		end := matchingToken(r.ts, r.i)
		if end < 0 {
			return nil, false
		}
		r.i = end + 1

		if t.text == "patchsetCreated" {
			events = append(events, models.Trigger{Event: "gerrit_patchset_created"})
		} else if event, ok := otherGerritEvents[t.text]; ok {
			events = append(events, models.Trigger{Event: event})
		} else {
			return nil, false
		}
		if r.take("]") {
			return events, true
		}
		if !r.take(",") {
			return nil, false
		}
		if r.take("]") {
			return events, true
		}
	}
	return nil, false
}
