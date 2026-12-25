package wrapper

import (
	"bytes"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/MustacheCase/zanadir/internal/repofs"
)

// miseConfigNames are the project config files mise reads, highest precedence first.
var miseConfigNames = []string{
	"mise.toml", ".mise.toml", "mise/config.toml", ".mise/config.toml",
	".config/mise.toml", ".config/mise/config.toml",
}

const (
	maxMiseConfigBytes = 1 << 20
	maxMiseNesting     = 64
)

type miseTask struct {
	dir       string
	run       []any
	depends   []any
	dependsOn []any
}

// miseFlagValues are the mise run flags that take a value.
var miseFlagValues = map[string]bool{
	"-C": true, "--cd": true, "-j": true, "--jobs": true, "-o": true, "--output": true,
	"-t": true, "--tool": true, "-E": true, "--env": true, "--timeout": true,
}

func (e *Expander) mise(dir string, args []string) {
	switch {
	case len(args) > 0 && (args[0] == "run" || args[0] == "r"):
		args = args[1:]
	case len(args) > 1 && args[0] == "tasks" && args[1] == "run":
		args = args[2:]
	default:
		return
	}
	var names []string
	expectName := true
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == ":::":
			expectName = true
		case arg == "-n" || arg == "--dry-run":
			return
		case (arg == "-C" || arg == "--cd") && i+1 < len(args):
			i++
			if next, ok := e.within(dir, args[i]); ok {
				dir = next
			}
		case miseFlagValues[arg] && i+1 < len(args):
			i++
		case strings.HasPrefix(arg, "-"):
		case expectName:
			names = append(names, strings.Trim(arg, `"'`))
			expectName = false
		}
	}
	tasks := e.miseTasks(dir)
	if len(names) == 0 {
		names = []string{"default"}
	}
	for _, name := range names {
		e.runMiseTasks(tasks, name)
	}
}

// miseTasks merges the tasks of every config from dir up to the repository
// root; a nearer directory and a higher-precedence file win.
func (e *Expander) miseTasks(dir string) map[string]*miseTask {
	tasks := map[string]*miseTask{}
	for {
		for _, name := range miseConfigNames {
			for task, def := range e.miseConfig(dir, name) {
				if _, ok := tasks[task]; !ok {
					tasks[task] = def
				}
			}
		}
		parent := filepath.Dir(dir)
		if _, ok := e.within(e.root, parent); !ok || parent == dir {
			return tasks
		}
		dir = parent
	}
}

func (e *Expander) miseConfig(dir, name string) map[string]*miseTask {
	file := filepath.Join(dir, filepath.FromSlash(name))
	if t, ok := e.misefiles[file]; ok {
		return t
	}
	tasks := map[string]*miseTask{}
	e.misefiles[file] = tasks
	if findFile(filepath.Dir(file), []string{filepath.Base(file)}) == "" {
		return tasks
	}
	data, err := repofs.ReadFileLimit(e.root, file, maxMiseConfigBytes)
	if err != nil || tomlNesting(data) > maxMiseNesting {
		return tasks
	}
	var doc struct {
		Tasks map[string]any `toml:"tasks"`
	}
	if _, err := toml.Decode(string(data), &doc); err != nil {
		return tasks
	}
	for task, raw := range doc.Tasks {
		def := &miseTask{dir: dir}
		switch v := raw.(type) {
		case string:
			def.run = []any{v}
		case []any:
			def.run = v
		case map[string]any:
			def.run = anyList(v["run"])
			def.depends = anyList(v["depends"])
			def.dependsOn = anyList(v["depends_post"])
			if file, ok := v["file"].(string); ok {
				def.run = append(def.run, file)
			}
			if sub, ok := v["dir"].(string); ok && !strings.Contains(sub, "{{") {
				if next, ok := e.within(dir, sub); ok {
					def.dir = next
				}
			}
			for _, alias := range anyList(v["alias"]) {
				if a, ok := alias.(string); ok {
					if _, taken := tasks[a]; !taken {
						tasks[a] = def
					}
				}
			}
		default:
			continue
		}
		tasks[task] = def
	}
	return tasks
}

func anyList(v any) []any {
	switch v := v.(type) {
	case string:
		return []any{v}
	case []any:
		return v
	}
	return nil
}

// runMiseTasks runs the task a name or glob pattern names.
func (e *Expander) runMiseTasks(tasks map[string]*miseTask, pattern string) {
	if _, ok := tasks[pattern]; ok || !strings.ContainsAny(pattern, "*?[") {
		e.runMiseTask(tasks, pattern)
		return
	}
	for _, name := range slices.Sorted(maps.Keys(tasks)) {
		if ok, _ := path.Match(pattern, name); ok {
			e.runMiseTask(tasks, name)
		}
	}
}

func (e *Expander) runMiseTask(tasks map[string]*miseTask, name string) {
	def, ok := tasks[name]
	if !ok || !e.once("mise "+def.dir+" "+name) || e.depth >= maxDepth {
		return
	}
	e.depth++
	defer func() { e.depth-- }()
	e.miseItems(tasks, def.dir, def.depends, true)
	e.miseItems(tasks, def.dir, def.run, false)
	e.miseItems(tasks, def.dir, def.dependsOn, true)
}

// miseItems follows run or depends entries. A table names other tasks; a
// string is a task, with its arguments, among depends and a script in run.
func (e *Expander) miseItems(tasks map[string]*miseTask, dir string, items []any, plainIsTask bool) {
	for _, item := range items {
		switch v := item.(type) {
		case string:
			if !plainIsTask {
				e.emit(dir, v)
			} else if fields := strings.Fields(v); len(fields) > 0 {
				e.runMiseTasks(tasks, fields[0])
			}
		case map[string]any:
			for _, ref := range append(anyList(v["task"]), anyList(v["tasks"])...) {
				if name, ok := ref.(string); ok {
					if fields := strings.Fields(name); len(fields) > 0 {
						e.runMiseTasks(tasks, fields[0])
					}
				}
			}
		}
	}
}

// tomlNesting returns how deeply arrays and inline tables nest, outside
// strings and comments, so a hostile file is refused before it is decoded.
func tomlNesting(data []byte) int {
	depth, deepest := 0, 0
	for i := 0; i < len(data); i++ {
		switch c := data[i]; c {
		case '#':
			for i < len(data) && data[i] != '\n' {
				i++
			}
		case '"', '\'':
			quote := string(c)
			if i+2 < len(data) && data[i+1] == c && data[i+2] == c {
				quote = strings.Repeat(quote, 3)
			}
			i += len(quote)
			for i < len(data) && !bytes.HasPrefix(data[i:], []byte(quote)) {
				if c == '"' && data[i] == '\\' {
					i++
				}
				i++
			}
			i += len(quote) - 1
		case '[', '{':
			depth++
			deepest = max(deepest, depth)
		case ']', '}':
			depth--
		}
	}
	return deepest
}
