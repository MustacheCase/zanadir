package parser

import (
	"cmp"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustacheCase/zanadir/internal/repofs"
	"github.com/MustacheCase/zanadir/language"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/utils"
)

// DependencyBotParser reads dependency-update bot configurations and fetched
// Dependabot security updates, which run outside CI jobs.
type DependencyBotParser struct{}

// Renovate accepts many names and reads the first it finds.
var botConfigs = []struct {
	tool  string
	paths []string
}{
	{
		tool:  "dependabot",
		paths: []string{".github/dependabot.yml", ".github/dependabot.yaml"},
	},
	{
		tool: "renovate",
		paths: []string{
			"renovate.json",
			"renovate.json5",
			".github/renovate.json",
			".github/renovate.json5",
			".gitlab/renovate.json",
			".renovaterc",
			".renovaterc.json",
			".renovaterc.json5",
		},
	},
}

// Exists reports whether root configures a dependency bot or has fetched
// Dependabot security updates enabled.
func (b *DependencyBotParser) Exists(root string) bool {
	for _, bot := range botConfigs {
		if utils.FirstFile(root, bot.paths...) != "" {
			return true
		}
	}
	_, ok := readDependabotSecurityUpdates(root)
	return ok
}

func readDependabotSecurityUpdates(root string) ([]string, bool) {
	data, err := repofs.ReadFile(root, filepath.Join(root, filepath.FromSlash(models.DependabotSecurityUpdatesFile)))
	return strings.Fields(string(data)), err == nil
}

// Parse reports one artifact per bot that watches the project's dependencies.
// A config zanadir cannot read still counts: it cannot tell. Fetched security
// updates apply only when Dependabot has no config, and have no file location.
func (b *DependencyBotParser) Parse(root string) ([]*models.Artifact, error) {
	var artifacts []*models.Artifact

	for _, bot := range botConfigs {
		rel := utils.FirstFile(root, bot.paths...)
		location := ""
		var updated []string
		if rel != "" {
			location = filepath.Join(root, rel)
			updated = updates(bot.tool, root, location)
			if onlyToolingEcosystems(updated) {
				continue
			}
		} else {
			if bot.tool != "dependabot" {
				continue
			}
			ecosystems, ok := readDependabotSecurityUpdates(root)
			if !ok || onlyToolingEcosystems(ecosystems) {
				continue
			}
		}
		job := &models.Job{Name: bot.tool, Package: bot.tool}
		if bot.tool == "dependabot" {
			job.Ecosystems = botLanguages(updated)
		}
		artifacts = append(artifacts, &models.Artifact{
			Name:            bot.tool,
			Location:        location,
			OutsidePipeline: true,
			// The tool name is the whole package so the rule can anchor on it.
			Jobs: []*models.Job{job},
		})
	}

	return artifacts, nil
}

// toolingEcosystems keep the CI and the dev container current rather than the
// code's dependencies, which is what the bots are counted for.
var toolingEcosystems = []string{"github-actions", "devcontainers"}

// dependabotLanguages maps package-ecosystem names to the languages zanadir
// detects from manifests. Dependabot's pip covers pipenv and poetry, and npm
// covers yarn and pnpm.
var dependabotLanguages = map[string]string{
	"bundler": language.Ruby, "cargo": language.Rust, "composer": language.PHP,
	"gomod": language.Go, "gradle": language.Java, "maven": language.Java,
	"npm": language.JavaScript, "bun": language.JavaScript,
	"nuget": language.CSharp, "dotnet-sdk": language.CSharp,
	"pip": language.Python, "uv": language.Python,
}

// botLanguages names the languages that ecosystems update. An ecosystem with no
// language, such as docker, is kept by name so the list still says what the
// bot is limited to; an empty list means the configuration could not say.
func botLanguages(ecosystems []string) []string {
	if len(ecosystems) == 0 {
		return nil
	}
	languages := make([]string, 0, len(ecosystems))
	for _, ecosystem := range ecosystems {
		languages = append(languages, cmp.Or(dependabotLanguages[ecosystem], ecosystem))
	}
	slices.Sort(languages)
	return slices.Compact(languages)
}

// updates lists what a bot's configuration updates: Dependabot's
// package-ecosystem entries, or Renovate's enabledManagers in a plain-JSON
// file. It is nil when the configuration cannot be read or does not say.
func updates(tool, root, path string) []string {
	var updated []string
	switch tool {
	case "dependabot":
		var config struct {
			Updates []struct {
				Ecosystem string `yaml:"package-ecosystem"`
			} `yaml:"updates"`
		}
		if readYAML(root, path, &config) != nil {
			return nil
		}
		for _, update := range config.Updates {
			updated = append(updated, update.Ecosystem)
		}
	default:
		var config struct {
			EnabledManagers []string `json:"enabledManagers"`
		}
		data, err := repofs.ReadFile(root, path)
		if err != nil || json.Unmarshal(data, &config) != nil {
			return nil
		}
		updated = config.EnabledManagers
	}
	return updated
}

func onlyToolingEcosystems(updated []string) bool {
	return len(updated) > 0 && !slices.ContainsFunc(updated, func(e string) bool { return !slices.Contains(toolingEcosystems, e) })
}

// NewDependencyBotParser returns a Parser for Dependabot and Renovate configuration.
func NewDependencyBotParser() Parser {
	return &DependencyBotParser{}
}
