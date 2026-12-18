// Package app builds zanadir's command line: the scan and fix commands, their flags and exit codes.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"

	"github.com/MustacheCase/zanadir/agenthook"
	"github.com/MustacheCase/zanadir/config"
	"github.com/MustacheCase/zanadir/gate"
	"github.com/MustacheCase/zanadir/handler"
	"github.com/MustacheCase/zanadir/mcpserver"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/remote"
	"github.com/MustacheCase/zanadir/skills"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "zanadir",
	Short: "Grades whether a repository's CI actually protects it",
	Long:  "zanadir reads a repository's CI configuration and reports which security and quality controls are missing, or wired so they cannot fail a build.",
}

var scanCmd = &cobra.Command{
	Use:   "scan",
	Args:  noArgs,
	Short: "Scans a repository's CI configuration",
	Long:  "The scan command reads a repository's CI configuration and reports the categories it does not cover.",
	Run:   run(config.CreateConfig, scanRepo),
}

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Args:  noArgs,
	Short: "Serves scan and fix to AI coding agents over the Model Context Protocol",
	Long:  "The mcp command runs a Model Context Protocol server on stdin and stdout, offering scan and fix as tools to coding agents such as Claude Code and Cursor.",
	RunE: func(cmd *cobra.Command, _ []string) error {
		dir, _ := cmd.Flags().GetString("dir")
		repoToken, _ := cmd.Flags().GetBool("repo-token")
		return serveMCP(cmd.Context(), mcpserver.Options{Version: Version(), Dir: dir, RepoToken: repoToken})
	},
}

var hookCmd = &cobra.Command{
	Use:   "hook",
	Args:  noArgs,
	Short: "Checks a coding agent's edit and reports only what it makes CI worse at",
	Long:  "The hook command reads a Claude Code PostToolUse hook's input on stdin. When the edited file is one a scan reads, it compares the working tree with the last commit and, if the edit weakens CI, prints a decision that tells the coding agent why. It prints nothing otherwise, and always exits 0.",
	Run: func(cmd *cobra.Command, _ []string) {
		if err := runHook(cmd.Context(), hookInput, stdout); err != nil {
			_, _ = fmt.Fprintf(stderr, "zanadir hook: %v\n", err)
		}
	},
}

var preCommitCmd = &cobra.Command{
	Use:   "pre-commit [file]...",
	Short: "Fails a commit that leaves the repository's CI weaker than the last commit",
	Long:  "The pre-commit command is a hook for the pre-commit framework (https://pre-commit.com). When one of the staged files is one a scan reads, or no files are given, it compares the working tree with the last commit and, if the commit weakens CI, prints what got worse and exits 1. It exits 0 otherwise, and on anything it cannot check, such as a repository's first commit.",
	Run: func(cmd *cobra.Command, files []string) {
		dir, _ := os.Getwd()
		weaker, err := runPreCommit(cmd.Context(), dir, files, stdout)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "zanadir pre-commit: %v\n", err)
		}
		if weaker {
			exit(1)
		}
	},
}

var fixCmd = &cobra.Command{
	Use:   "fix",
	Args:  noArgs,
	Short: "Prints CI configuration for the categories a scan reports as missing",
	Long:  "The fix command prints ready-to-paste CI configuration for each uncovered category, so a scan result can be acted on without leaving the tool.",
	Run:   run(config.CreateFixConfig, fixRepo),
}

var skillsCmd = &cobra.Command{
	Use:   "skills",
	Args:  noArgs,
	Short: "Checks a repository's agent skills for problems",
	Long:  "The skills command finds every SKILL.md in a repository and reports skills that cannot load, will rarely trigger, link to missing files, or do something unsafe.",
	Run:   run(config.CreateSkillsConfig, checkSkills),
}

// exit, stderr, fetchRepository, interrupts and the hook are replaced in tests.
var (
	exit                      = os.Exit
	stdout          io.Writer = os.Stdout
	stderr          io.Writer = os.Stderr
	fetchRepository           = remote.FetchWith
	serveMCP                  = mcpserver.Run
	runHook                   = agenthook.Run
	runPreCommit              = agenthook.PreCommit
	hookInput       io.Reader = os.Stdin
	interrupts                = defaultInterrupts
)

func defaultInterrupts() (<-chan os.Signal, func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	return signals, func() { signal.Stop(signals) }
}

// githubToken is the token a remote scan sends, if the environment has one.
// run builds a command's configuration and does its work, exiting non-zero
// on any failure.
func run(build func(*cobra.Command) (*config.Config, error), do func(*config.Config) error) func(*cobra.Command, []string) {
	return func(cmd *cobra.Command, _ []string) {
		cfg, err := build(cmd)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
			exit(1)
			return
		}

		// A cancelled CI job sends SIGTERM. The download is abandoned, and the
		// fetched copy removed, before exiting as the signal would have.
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		signals, stop := interrupts()
		defer stop()
		var mu sync.Mutex
		cleanup := func() {}
		fetched, finished, exited := make(chan struct{}), make(chan struct{}), make(chan struct{})
		defer close(finished)
		go func() {
			select {
			case sig := <-signals:
				cancel()
				<-fetched
				mu.Lock()
				cleanup()
				mu.Unlock()
				exit(128 + signalNumber(sig))
				close(exited)
			case <-finished:
			}
		}()
		// Once interrupted, the exit is the signal's: exit returns only in tests.
		interrupted := func() bool {
			if ctx.Err() != nil {
				<-exited
				return true
			}
			return false
		}

		if cfg.Repo != nil {
			var remove func()
			cfg.Dir, remove, err = fetchRepository(ctx, *cfg.Repo, remote.Token(), remote.Options{Skills: cfg.Skills})
			if err == nil {
				mu.Lock()
				cleanup = remove
				mu.Unlock()
			}
		}
		if err == nil && cfg.Compare != "" {
			var remove func()
			cfg.CompareDir, remove, err = fetchBase(ctx, cfg)
			if err == nil {
				mu.Lock()
				head := cleanup
				cleanup = func() { head(); remove() }
				mu.Unlock()
			}
		}
		close(fetched)
		if interrupted() {
			return
		}
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
			exit(1)
			return
		}
		// exit does not run deferred calls, so the fetched copy goes first.
		err = do(cfg)
		if interrupted() {
			return
		}
		mu.Lock()
		cleanup()
		mu.Unlock()
		if err != nil {
			_, _ = fmt.Fprint(stderr, scanErrorReport(err))
			exit(1)
		}
	}
}

// noArgs refuses a stray word, as in --enforce false, which would otherwise
// be ignored. An empty argument is not one: the runner passes an action's
// unset optional input to the container as "".
func noArgs(cmd *cobra.Command, args []string) error {
	return cobra.NoArgs(cmd, slices.DeleteFunc(slices.Clone(args), func(arg string) bool { return arg == "" }))
}

// fetchBase downloads the ref --compare names, of the repository --repo
// names or the checkout's GitHub origin.
func fetchBase(ctx context.Context, cfg *config.Config) (string, func(), error) {
	var repo remote.Repository
	if cfg.Repo != nil {
		repo = *cfg.Repo
	} else {
		origin, err := gate.Origin(cfg.Dir)
		if err != nil {
			return "", nil, fmt.Errorf("--compare reads the base from GitHub, and %s has no GitHub origin (%w); check the base out and use --compare-dir", cfg.Dir, err)
		}
		repo = origin
	}
	repo.Ref = cfg.Compare
	dir, remove, err := fetchRepository(ctx, repo, remote.Token(), remote.Options{})
	if err != nil {
		return "", nil, fmt.Errorf("fetching the base %s: %w", cfg.Compare, err)
	}
	return dir, remove, nil
}

func signalNumber(sig os.Signal) int {
	if number, ok := sig.(syscall.Signal); ok {
		return int(number)
	}
	return 1
}

// addSharedFlags defines the flags scan and fix both take.
func addSharedFlags(cmd *cobra.Command) {
	cmd.Flags().StringP("dir", "d", "", "Path to the repository directory (required unless --repo is given)")
	cmd.Flags().String("repo", "", "Scan a GitHub repository without cloning it: github.com/owner/name[@ref]; uses GITHUB_TOKEN if set (optional)")
	cmd.Flags().StringSliceP("excluded-categories", "e", []string{}, "List of excluded categories (optional)")
	cmd.Flags().Bool("debug", false, "Run the tool using debug mode (optional)")
	cmd.Flags().StringP("config", "c", "", "Read flag values from this YAML file; flags given on the command line win (optional)")
}

// NewApp initializes the CLI application
func NewApp() *cobra.Command {
	rootCmd.AddCommand(scanCmd, fixCmd, mcpCmd, skillsCmd, hookCmd, preCommitCmd)
	mcpCmd.Flags().StringP("dir", "d", "", "Repository the tools read when a call names none, and the directory a call's dir must stay inside (optional; default: the working directory)")
	mcpCmd.Flags().Bool("repo-token", false, "Let repo fetches use GITHUB_TOKEN or GH_TOKEN, so the tools can read private repositories (optional; default: anonymous)")
	rootCmd.Version = Version()

	addSharedFlags(scanCmd)
	scanCmd.Flags().Bool("enforce", false, "Fails the CI process when any category is uncovered (optional)")
	scanCmd.Flags().StringSlice("fail-on", []string{}, "Fail only when these specific categories are uncovered (optional)")
	scanCmd.Flags().Bool("fail-on-weakened", false, "Also fail when a category has tooling that cannot fail a build (optional)")
	scanCmd.Flags().Bool("required-checks", false, "Read the default branch's required checks from GitHub: a control enforces only if its check must pass to merge; uses GITHUB_TOKEN if set (optional)")
	scanCmd.Flags().String("baseline", "", "Path to a baseline file of already-accepted gaps (optional)")
	scanCmd.Flags().Bool("write-baseline", false, "Write the current uncovered categories to the baseline file and exit successfully (optional)")
	scanCmd.Flags().StringP("output", "o", "table", "Output format of the tool (table, json, sarif, markdown) (optional)")
	scanCmd.Flags().String("output-file", "", "Write the report to this file instead of stdout (optional)")
	scanCmd.Flags().String("badge", "", "Write a shields.io endpoint badge of the coverage score to this path (optional)")
	scanCmd.Flags().String("compare", "", "Report only what got worse than this ref of the repository on GitHub, such as a pull request's base, and fail on that alone; uses GITHUB_TOKEN if set (optional)")
	scanCmd.Flags().String("compare-dir", "", "As --compare, against a checkout of the base in this directory (optional)")

	addSharedFlags(fixCmd)
	fixCmd.Flags().Bool("write", false, "Generate .github/workflows/zanadir-suggested.yml instead of printing (optional)")

	skillsCmd.Flags().StringP("dir", "d", "", "Path to the repository directory (required unless --repo is given)")
	skillsCmd.Flags().String("repo", "", "Check a GitHub repository's skills without cloning it: github.com/owner/name[@ref]; uses GITHUB_TOKEN if set (optional)")
	skillsCmd.Flags().StringP("output", "o", "table", "Output format of the tool (table, json, sarif, markdown) (optional)")
	skillsCmd.Flags().Bool("enforce", false, "Fails when any skill has an error-level problem (optional)")
	skillsCmd.Flags().Bool("home", false, "Check your own skills instead of a repository's: those in ~/.claude/skills, enabled Claude Code plugins, ~/.agents/skills, ~/.codex/skills and ~/.cursor/skills (optional)")

	return rootCmd
}

// scanErrorReport words a failed scan. An enforcement failure is the tool
// doing its job, so it names the categories - not obvious once --fail-on or a
// baseline narrows enforcement down. Both go to stderr, so a JSON or SARIF
// report on stdout stays parseable.
func scanErrorReport(err error) string {
	var enforceErr *models.EnforceError
	if errors.As(err, &enforceErr) {
		return fmt.Sprintf("Enforcement failed: %v\n", err)
	}
	return fmt.Sprintf("Error: scan repo failed: %v\n", err)
}

func scanRepo(cfg *config.Config) error {
	h, err := handler.Setup(cfg.Rules...)
	if err != nil {
		return err
	}
	return h.Execute(cfg)
}

func fixRepo(cfg *config.Config) error {
	h, err := handler.Setup(cfg.Rules...)
	if err != nil {
		return err
	}
	return h.Fix(cfg, os.Stdout)
}

func findSkills(cfg *config.Config) (skills.Report, error) {
	if cfg.Home {
		return skills.RunHome(cfg.Dir), nil
	}
	return skills.Run(cfg.Dir)
}

func checkSkills(cfg *config.Config) error {
	report, err := findSkills(cfg)
	if err != nil {
		return err
	}
	switch cfg.Output {
	case config.OutputJSON:
		err = report.WriteJSON(stdout)
	case config.OutputSARIF:
		err = report.WriteSARIF(stdout)
	case config.OutputMarkdown:
		err = report.WriteMarkdown(stdout)
	default:
		err = report.WriteTable(stdout)
	}
	if err == nil && cfg.Enforce && report.Errors() > 0 {
		err = models.NewEnforceError(fmt.Sprintf("%d skill problems of error severity", report.Errors()))
	}
	return err
}
