package buildfile

import (
	"encoding/xml"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
)

const failureIgnore = "maven.test.failure.ignore"

// The phases that run the tests.
var testPhases = []string{"test", "package", "verify", "install", "deploy"}

func parseMaven(dir string, words []string) (invocation, bool) {
	inv := invocation{maven: true, dir: dir, properties: map[string]string{}}
	tests := false
	for i := 0; i < len(words); i++ {
		word := unquote(words[i])
		if value, ok := option(words, &i, "-f", "--file"); ok {
			if path.IsAbs(value) {
				return inv, false
			}
			if path.Base(value) == "pom.xml" {
				value = path.Dir(value)
			} else if strings.HasSuffix(value, ".xml") {
				return inv, false
			}
			inv.dir = path.Join(dir, value)
			continue
		}
		if value, ok := option(words, &i, "-pl", "--projects"); ok {
			for _, name := range strings.Split(value, ",") {
				// An artifact id or an exclusion cannot be followed.
				if strings.ContainsAny(name, ":!$") {
					return inv, false
				}
				inv.only = append(inv.only, path.Join(inv.dir, name))
			}
			continue
		}
		if value, ok := option(words, &i, "-P", "--activate-profiles"); ok {
			inv.profiles = append(inv.profiles, strings.Split(value, ",")...)
			continue
		}
		switch {
		case strings.HasPrefix(word, "-P"):
			inv.profiles = append(inv.profiles, strings.Split(word[2:], ",")...)
		case strings.HasPrefix(word, "-D"):
			name, value, found := strings.Cut(word[2:], "=")
			if !found {
				value = "true"
			}
			inv.properties[name] = unquote(value)
		case slices.Contains(testPhases, word) || word == "surefire:test":
			tests = true
		}
	}
	return inv, tests
}

type pom struct {
	Modules    []string   `xml:"modules>module"`
	Properties properties `xml:"properties"`
	Build      pomBuild   `xml:"build"`
	Profiles   []struct {
		ID         string `xml:"id"`
		Activation *struct {
			ByDefault string `xml:"activeByDefault"`
		} `xml:"activation"`
		Modules    []string   `xml:"modules>module"`
		Properties properties `xml:"properties"`
		Build      pomBuild   `xml:"build"`
	} `xml:"profiles>profile"`
}

type properties struct {
	Items []struct {
		XMLName xml.Name
		Value   string `xml:",chardata"`
	} `xml:",any"`
}

type pomBuild struct {
	Managed []plugin `xml:"pluginManagement>plugins>plugin"`
	Plugins []plugin `xml:"plugins>plugin"`
}

type plugin struct {
	ArtifactID    string              `xml:"artifactId"`
	Configuration pluginConfiguration `xml:"configuration"`
	Executions    []struct {
		ID            string              `xml:"id"`
		Configuration pluginConfiguration `xml:"configuration"`
	} `xml:"executions>execution"`
}

type pluginConfiguration struct {
	TestFailureIgnore string `xml:"testFailureIgnore"`
}

// declared is what a POM and its parents say before properties are resolved.
type declared struct {
	// surefire is testFailureIgnore, "" when unset.
	surefire, surefireFile string
	properties             map[string]setting
	// doubt is set by a profile whose activation cannot be told.
	doubt bool
}

func (d *declared) read(file string, props properties, build pomBuild) {
	for _, p := range props.Items {
		d.properties[p.XMLName.Local] = setting{file: file, text: strings.TrimSpace(p.Value)}
	}
	for _, p := range slices.Concat(build.Managed, build.Plugins) {
		if strings.TrimSpace(p.ArtifactID) != "maven-surefire-plugin" {
			continue
		}
		value := strings.TrimSpace(p.Configuration.TestFailureIgnore)
		for _, e := range p.Executions {
			set := strings.TrimSpace(e.Configuration.TestFailureIgnore)
			switch {
			case set == "" || value != "":
			case strings.TrimSpace(e.ID) == "default-test":
				value = set
			// Another execution runs only some of the tests.
			case set != "false":
				d.doubt = true
			}
		}
		if value != "" {
			d.surefire, d.surefireFile = value, file
		}
	}
}

// failures resolves testFailureIgnore as Surefire would: the plugin's
// configuration, else the property it defaults to.
func (d *declared) failures(inv invocation) setting {
	value, file := d.surefire, d.surefireFile
	text := "<testFailureIgnore>" + value + "</testFailureIgnore>"
	name, reference := strings.CutPrefix(value, "${")
	name = strings.TrimSuffix(name, "}")
	if value == "" {
		name, reference = failureIgnore, true
	}
	if reference {
		if set, ok := inv.properties[name]; ok {
			value = set
			// The command's own flag is graded by the rule.
			if value == "true" {
				value = "false"
			}
		} else if set, ok := d.properties[name]; ok {
			value, file = set.text, set.file
			text = "<" + name + ">" + value + "</" + name + ">"
		} else if d.surefire == "" {
			value = "false"
		} else {
			value = "${" + name + "}"
		}
	}
	switch {
	case strings.EqualFold(value, "true"):
		return setting{state: ignored, file: file, text: text}
	case d.doubt || strings.Contains(value, "${"):
		return setting{state: unclear}
	}
	return setting{state: fails}
}

func readPOM(text string) (pom, bool) {
	var p pom
	decoder := xml.NewDecoder(strings.NewReader(text))
	// The settings are ASCII whatever the file's encoding.
	decoder.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	return p, decoder.Decode(&p) == nil
}

// mavenModules follows the modules of the POM in inv.dir, each inheriting
// what the one that lists it declares.
func (f *Files) mavenModules(fsys fs.FS, inv invocation) []module {
	var modules []module
	seen := map[string]bool{}
	var walk func(file string, inherited declared)
	walk = func(file string, inherited declared) {
		if !fs.ValidPath(file) || seen[file] {
			return
		}
		seen[file] = true
		text, ok := f.read(fsys, file)
		if !ok {
			return
		}
		p, ok := readPOM(text)
		if !ok {
			return
		}
		dir := path.Dir(file)
		here := inherited
		here.properties = map[string]setting{}
		for name, value := range inherited.properties {
			here.properties[name] = value
		}
		here.read(file, p.Properties, p.Build)
		children := p.Modules
		for _, profile := range p.Profiles {
			byDefault := profile.Activation != nil && strings.TrimSpace(profile.Activation.ByDefault) == "true"
			switch {
			case slices.Contains(inv.profiles, strings.TrimSpace(profile.ID)) || byDefault && len(inv.profiles) == 0:
				here.read(file, profile.Properties, profile.Build)
				children = append(children, profile.Modules...)
			case profile.Activation != nil && !byDefault:
				maybe := declared{properties: map[string]setting{}}
				maybe.read(file, profile.Properties, profile.Build)
				if maybe.failures(inv).state != fails {
					here.doubt = true
				}
			}
		}

		tests := isDir(fsys, path.Join(dir, "src", "test"))
		// An aggregator without sources has no tests of its own.
		single := len(children) == 0
		selected := len(inv.only) == 0 || slices.Contains(inv.only, dir)
		if selected && (tests || single) {
			modules = append(modules, module{setting: here.failures(inv), dir: dir})
		}
		for _, child := range children {
			next := path.Join(dir, strings.TrimSpace(child))
			if !strings.HasSuffix(next, ".xml") {
				next = path.Join(next, "pom.xml")
			}
			walk(next, here)
		}
	}
	walk(path.Join(inv.dir, "pom.xml"), declared{properties: map[string]setting{}})

	// A module without tests counts only when no module has any.
	tested := slices.DeleteFunc(slices.Clone(modules), func(m module) bool { return !isDir(fsys, path.Join(m.dir, "src", "test")) })
	if len(tested) > 0 {
		return tested
	}
	return modules
}
