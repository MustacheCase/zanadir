package grading

import (
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/matcher"
	"github.com/MustacheCase/zanadir/parser"
	"github.com/MustacheCase/zanadir/rules"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Executable quotes and directory prefixes must not change either recognition
// or the command-specific evidence used to grade a control.
func TestQuotedToolPathsGradeLikeBareCommands(t *testing.T) {
	for _, tt := range []struct {
		name, run, category string
		want                Verdict
	}{
		{"bare grant", "grant check dir:.", "License Compliance", Enforcing},
		{"relative grant", "./bin/grant check dir:.", "License Compliance", Enforcing},
		{"absolute grant", "/opt/bin/grant check dir:.", "License Compliance", Enforcing},
		{"double quoted grant", `"$RUNNER_TEMP/grant" check dir:.`, "License Compliance", Enforcing},
		{"single quoted grant", `'./bin/grant' check dir:.`, "License Compliance", Enforcing},
		{"grant path with spaces", `"/opt/tool cache/grant" check dir:.`, "License Compliance", Enforcing},
		{"grant list", `"./bin/grant" list dir:.`, "License Compliance", Enforcing},
		{"swallowed grant", `"$RUNNER_TEMP/grant" check dir:. || true`, "License Compliance", Advisory},
		{"reraised grant", `"$RUNNER_TEMP/grant" check dir:. || exit 1`, "License Compliance", Enforcing},
		{"conditional grant", `if "./bin/grant" check dir:.; then echo done; fi`, "License Compliance", Advisory},
		{"bare semgrep ci", "semgrep ci", "SAST", Enforcing},
		{"quoted semgrep ci", `"./bin/semgrep" ci`, "SAST", Enforcing},
		{"quoted semgrep scan", `"./bin/semgrep" scan`, "SAST", Advisory},
		{"quoted semgrep error", `"./bin/semgrep" scan --error`, "SAST", Enforcing},
		{"quoted opengrep scan", `"./bin/opengrep" scan .`, "SAST", Advisory},
		{"quoted opengrep error", `"./bin/opengrep" scan --error .`, "SAST", Enforcing},
		{"opengrep ci", "opengrep ci", "SAST", Enforcing},
		{"opengrep global flag ci", `"$RUNNER_TEMP/opengrep" --debug ci`, "SAST", Enforcing},
		{"opengrep scan without subcommand", "opengrep --config auto .", "SAST", Advisory},
		{"opengrep scan with no-error", "opengrep scan --no-error .", "SAST", Advisory},
		{"opengrep wrapper script", "scripts/run-opengrep.sh --changed --sarif --error", "SAST", Enforcing},
		{"quoted trivy fails", `"./bin/trivy" fs --exit-code 1 .`, "SCA", Enforcing},
		{"quoted trivy reports", `"./bin/trivy" fs .`, "SCA", Advisory},
		{"quoted trivy zero", `"./bin/trivy" fs --exit-code 0 .`, "SCA", Advisory},
		{"trivy environment retained", `TRIVY_EXIT_CODE=1 "./bin/trivy" fs .`, "SCA", Enforcing},
		{"neighbor flag cannot enforce", "gitleaks detect --exit-code 1\n\"./bin/trivy\" fs .", "SCA", Advisory},
		{"neighbor flag cannot weaken", "gitleaks detect --exit-code 0\n\"./bin/trivy\" fs --exit-code 1 .", "SCA", Enforcing},
		{"neighbor failure is unrelated", "gitleaks detect || true\n\"./bin/grant\" check dir:.", "License Compliance", Enforcing},
		{"trivy behind timeout", `timeout 10m "./bin/trivy" fs --exit-code 1 .`, "SCA", Enforcing},
		{"trivy behind taskset", `taskset -c 5-7 "$root/trivy" fs --exit-code 1 .`, "SCA", Enforcing},
		{"trivy behind stacked wrappers", `sudo -E timeout 10m nice -n 5 "./bin/trivy" fs --exit-code 1 .`, "SCA", Enforcing},
		{"trivy behind timeout reports", `timeout 10m "./bin/trivy" fs .`, "SCA", Advisory},
		{"swallowed trivy behind timeout", `timeout 10m "./bin/trivy" fs --exit-code 1 . || true`, "SCA", Advisory},
		{"trivy behind an unknown option", `timeout --frobnicate 5 "./bin/trivy" fs --exit-code 1 .`, "SCA", ""},
		{"trivy in the background", `sudo -b "./bin/trivy" fs --exit-code 1 .`, "SCA", ""},
		{"bats behind timeout", "timeout 10m bats --tap test", "Unit Tests", Enforcing},
		{"quoted bats behind sudo", `sudo -E "./test/bats/bin/bats" --tap test`, "Unit Tests", Enforcing},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  check:
    steps:
      - run: |
          `+strings.ReplaceAll(tt.run, "\n", "\n          ")+`
`)
			assert.Equal(t, tt.want, verdicts[tt.category])
		})
	}
}

// A step that fails on the report a weakened scanner wrote is unknown, not
// advisory, but only when the later check reads that report (#852).
func TestTrivyReportSelfFailGradesUnknown(t *testing.T) {
	const scan = "trivy fs --exit-code 0 --format json --output report.json .\n"
	for _, tt := range []struct {
		name, run string
		want      Verdict
	}{
		{"fails on the report it wrote", scan +
			"critical=$(jq '[.Results[]?.Vulnerabilities[]? | select(.Severity == \"CRITICAL\")] | length' report.json)\n" +
			"if [[ \"$critical\" != \"0\" ]]; then\n  exit 1\nfi", Unknown},
		{"fails on the report on one line", scan + "jq -e '.Results == null' report.json || exit 1", Unknown},
		{"output flag with equals", "trivy fs --exit-code 0 --output=report.json .\njq -e '.Results == null' report.json || exit 1", Unknown},
		{"fails on a different file", scan + "if grep -q CRITICAL other.json; then exit 1; fi", Advisory},
		{"writes a report and stops", "trivy fs --exit-code 0 --output report.json .", Advisory},
		{"exits without a report file", "trivy fs --exit-code 0 .\nexit 1", Advisory},
		{"fails on a file it never checked", scan + "[ -f sbom.json ] || exit 1", Advisory},
		{"report to stdout", "trivy fs --exit-code 0 --format json --output - . | tee out\n[ -s out ] || exit 1", Advisory},
		{"mentions the report before failing elsewhere", scan + "exit 1\ncat report.json", Advisory},
		{"exit-code 1 still enforces", "trivy fs --exit-code 1 .", Enforcing},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  check:
    steps:
      - run: |
          `+strings.ReplaceAll(tt.run, "\n", "\n          ")+`
`)
			assert.Equal(t, tt.want, verdicts["SCA"])
		})
	}
}

func TestGrantQuotedPathInYAMLScalar(t *testing.T) {
	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  check:
    steps:
      - run: '"$RUNNER_TEMP/grant" check dir:.'
`)
	assert.Equal(t, Enforcing, verdicts["License Compliance"])
}

func TestSvelteAndAstroTypeCheckersGradeOnPullRequests(t *testing.T) {
	for _, tt := range []struct {
		name, run string
		want      Verdict
	}{
		{"svelte-check enforces", "svelte-check --tsconfig ./tsconfig.json", Enforcing},
		{"astro check enforces", "npx astro check", Enforcing},
		{"swallowed svelte-check is advisory", "svelte-check || true", Advisory},
		{"installing svelte-check is not covered", "pnpm add -D svelte-check", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  check:
    steps:
      - run: `+tt.run+`
`)
			assert.Equal(t, tt.want, verdicts["Linter"])
		})
	}
}

// A continue-on-error expression may or may not let the step fail, so the
// control is unknown - neither enforcing nor advisory.
func TestContinueOnErrorExpressionGradesUnknown(t *testing.T) {
	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: gitleaks detect
        continue-on-error: ${{ matrix.experimental }}
      - run: semgrep ci
        continue-on-error: true
`)
	assert.Equal(t, Unknown, verdicts["Secrets Detection"])
	assert.Equal(t, Advisory, verdicts["SAST"])
}

// An if: that skips nothing, or only a bot, grades as if it were not there; any
// other stays unread (#944).
func TestUnconditionalIfGradesLikeNoIf(t *testing.T) {
	for _, tt := range []struct {
		condition string
		expected  Verdict
	}{
		{"always()", Enforcing},
		{"${{ always() }}", Enforcing},
		{"success()", Enforcing},
		{"!cancelled()", Enforcing},
		{"${{ ! cancelled() }}", Enforcing},
		{"github.actor != 'dependabot[bot]'", Enforcing},
		{"github.triggering_actor != 'dependabot[bot]'", Enforcing},
		{"github.event.pull_request.user.login!='dependabot[bot]'", Enforcing},
		{"${{ github.actor != 'dependabot[bot]' && github.actor != 'renovate[bot]' }}", Enforcing},
		{"always() && github.actor != 'Renovate[bot]'", Enforcing},
		{"github.actor != 'alice'", Unknown},
		{"github.actor == 'dependabot[bot]'", Unknown},
		{"github.event.sender.login != 'dependabot[bot]'", Unknown},
		{"github.event_name == 'push'", Unknown},
		{"failure()", Unknown},
		{"cancelled()", Unknown},
		{"!always()", Unknown},
		{"(always())", Unknown},
		{"always() || github.event_name == 'push'", Unknown},
		{"always() && github.event_name == 'push'", Unknown},
		{"github.event_name == 'push' && always()", Unknown},
		{"always() || github.actor != 'dependabot[bot]'", Unknown},
	} {
		for level, workflow := range map[string]string{
			"step": "on: pull_request\njobs:\n  check:\n    steps:\n      - run: pytest\n        if: \"" + tt.condition + "\"\n",
			"job":  "on: pull_request\njobs:\n  check:\n    if: \"" + tt.condition + "\"\n    steps:\n      - run: pytest\n",
		} {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tt.expected, verdicts["Unit Tests"], "%s if: %s", level, tt.condition)
		}
	}
}

// The step's condition, its job's and a continue-on-error expression are read together.
func TestUnconditionalIfNeedsEveryLevel(t *testing.T) {
	for _, tt := range []struct {
		name, job, step string
		expected        Verdict
	}{
		{"both levels", "if: always()", "if: github.actor != 'dependabot[bot]'", Enforcing},
		{"over several lines", "if: |\n      github.actor != 'dependabot[bot]' &&\n      github.actor != 'renovate[bot]'", "if: success()", Enforcing},
		{"continue-on-error off", "if: always()\n    continue-on-error: false", "if: always()", Enforcing},
		{"continue-on-error on", "if: always()\n    continue-on-error: true", "if: always()", Advisory},
		{"continue-on-error decided at run time", "if: always()\n    continue-on-error: ${{ matrix.experimental }}", "if: always()", Unknown},
		{"a job condition nobody can read", "if: github.ref == 'refs/heads/main'", "if: always()", Unknown},
		{"a step condition nobody can read", "if: always()", "if: matrix.os == 'ubuntu-latest'", Unknown},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  check:
    `+tt.job+`
    steps:
      - run: pytest
        `+tt.step+`
`)
			assert.Equal(t, tt.expected, verdicts["Unit Tests"])
		})
	}
}

// revive exits 0 on findings unless -set_exit_status is given, and a -config
// file can set the exit code some other way.
func TestReviveExitsZeroUnlessSetExitStatus(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"revive -set_exit_status ./...":                    Enforcing,
		"revive ./...":                                     Advisory,
		"revive -config revive.toml -formatter json ./...": Unknown,
		"revive $(go list ./...)":                          Unknown,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// misspell exits 0 on findings unless -error is given (then 2).
func TestMisspellExitsZeroUnlessError(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"misspell -error .": Enforcing,
		`find . -name "*.go" -type f | xargs ./misspell -error`: Enforcing,
		"misspell .":                Advisory,
		"misspell -w README.md":     Advisory,
		"misspell -error . || true": Advisory,
		"curl -L -o ./install-misspell.sh https://git.io/misspell": "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// Periphery exits 0 on unused code unless --strict is given; a --config file
// may set strict: true.
func TestPeripheryExitsZeroUnlessStrict(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"periphery scan --strict --disable-update-check": Enforcing,
		"periphery scan": Advisory,
		"periphery scan --config .periphery.yml --skip-build --format json": Unknown,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  dead-code:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// A rustup toolchain after cargo does not hide the sub-command from the rule.
func TestCargoToolchainRulesGradeLikeThePlainCommand(t *testing.T) {
	for _, tc := range []struct {
		run, category string
		expected      Verdict
	}{
		{"cargo +nightly fmt --all -- --check", "Linter", Enforcing},
		{"cargo +stable clippy -- -D warnings", "Linter", Enforcing},
		{"cargo +beta test --workspace", "Unit Tests", Enforcing},
		{"cargo +nightly llvm-cov --lcov --output-path lcov.info", "Coverage", Enforcing},
		{"cargo +1.99.1 test -p poc --features sandbox --no-run", "Unit Tests", ""},
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  rust:
    steps:
      - run: `+tc.run+`
`)
		assert.Equal(t, tc.expected, verdicts[tc.category], tc.run)
	}
}

func TestCargoHackRulesGradeLikeThePlainCommand(t *testing.T) {
	for _, tc := range []struct {
		run, category string
		expected      Verdict
	}{
		{"cargo hack test --each-feature --workspace", "Unit Tests", Enforcing},
		{"cargo hack --feature-powerset --depth 2 test --tests", "Unit Tests", Enforcing},
		{"cargo hack nextest run --feature-powerset --partition ${{ matrix.partition }}", "Unit Tests", Enforcing},
		{"cargo hack clippy --feature-powerset -- -D warnings", "Linter", Enforcing},
		{"cargo hack test --feature-powerset || true", "Unit Tests", Advisory},
		{"cargo hack test --each-feature --no-run", "Unit Tests", ""},
		{"cargo hack check --feature-powerset", "Unit Tests", ""},
		{"cargo hack check --feature-powerset", "Linter", ""},
		{"cargo hack --print-command-list test --feature-powerset", "Unit Tests", ""},
		{"cargo hack --version", "Unit Tests", ""},
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  features:
    steps:
      - run: `+tc.run+`
`)
		assert.Equal(t, tc.expected, verdicts[tc.category], tc.run)
	}
}

// buildifier defaults to -mode=fix and -lint=off (exits 0 on findings);
// -mode=check, -mode=diff (-d) or -lint=warn fail the build unless -format=...
// is passed, and -config may set mode/lint in a file.
func TestBuildifierExitsZeroUnlessCheckMode(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"buildifier -mode=check -r .":                   Enforcing,
		"buildifier -lint=warn -r .":                    Enforcing,
		"buildifier -r .":                               Advisory,
		"buildifier -mode=fix -lint=fix -r .":           Advisory,
		"buildifier -mode=check -format=json -r .":      Advisory,
		"buildifier -config=tools/buildifier.json -r .": Unknown,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// license-checker only lists licences unless --failOn or --onlyAllow makes it
// fail.
func TestLicenseCheckerExitsZeroUnlessFailFlag(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"npx license-checker --json --out licenses.json":                      Advisory,
		"npx license-checker --production --onlyAllow \"MIT;ISC;Apache-2.0\"": Enforcing,
		"license-checker --failOn \"GPL-3.0;AGPL-3.0\"":                       Enforcing,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  licenses:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["License Compliance"], run)
	}
}

// pip-licenses only lists licences unless --fail-on or --allow-only makes it
// fail, written in full, as a unique prefix, or as -F or -A, alone or after
// other short flags. --warn-on only warns.
func TestPipLicensesExitsZeroUnlessFailFlag(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"pip-licenses --format=markdown --output-file=THIRD_PARTY.md": Advisory,
		"uvx pip-licenses --from=mixed":                               Advisory,
		"pip-licenses --warn-on=\"GPL\"":                              Advisory,
		"pip-licenses -sW GPL":                                        Advisory,
		"pip-licenses --fail-on=\"GPL;AGPL\"":                         Enforcing,
		"pip-licenses --allow-only=\"MIT;BSD License;Apache Software License\" --partial-match": Enforcing,
		"pip-licenses -A \"MIT License\"":        Enforcing,
		"pip-licenses -sF GPL":                   Enforcing,
		"pip-licenses --fail GPL":                Enforcing,
		"pip-licenses --allow MIT":               Enforcing,
		"python -m piplicenses --allow-only MIT": Enforcing,
		"pip-licenses ${{ inputs.flags }}":       Unknown,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  licenses:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["License Compliance"], run)
	}
}

// licensecheck exits 0 on an incompatible licence unless --zero, or a config
// file, says otherwise.
func TestLicensecheckExitsZeroUnlessZeroFlag(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"licensecheck":                          Advisory,
		"licensecheck --format markdown":        Advisory,
		"licensecheck --fail-licenses GPL":      Advisory,
		"licensecheck --zero":                   Enforcing,
		"licensecheck --format markdown --zero": Enforcing,
		"licensecheck -0 --format markdown":     Enforcing,
		"uv run licensecheck --zero":            Enforcing,
		"licensecheck ${{ inputs.flags }}":      Unknown,
		"pip install licensecheck":              "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  licenses:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["License Compliance"], run)
	}
}

// The pip-licenses image run as a docker:// step gets its flags from args.
func TestPipLicensesDockerStepReadsArgs(t *testing.T) {
	for args, expected := range map[string]Verdict{
		"":              Advisory,
		"--summary":     Advisory,
		"--fail-on GPL": Enforcing,
		"-A MIT":        Enforcing,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/licenses.yml", `
on: pull_request
jobs:
  licenses:
    steps:
      - uses: docker://ghcr.io/raimon49/pip-licenses:6.0.1
        with:
          args: "`+args+`"
`)
		assert.Equal(t, expected, verdicts["License Compliance"], args)
	}
}

// lockfile-lint checks nothing unless a validator is enabled; a bare command
// may get its path and validators from configuration that is not read here.
func TestLockfileLintExitsZeroUnlessValidator(t *testing.T) {
	for _, tt := range []struct {
		name, run string
		want      Verdict
	}{
		{"https", "npx lockfile-lint --path package-lock.json --validate-https", Enforcing},
		{"hosts", "npx lockfile-lint --path yarn.lock --allowed-hosts npm yarn", Enforcing},
		{"schemes", `npx lockfile-lint --path yarn.lock --allowed-schemes "https:" "git+https:"`, Enforcing},
		{"urls", "npx lockfile-lint --path yarn.lock --allowed-urls https://example.com/package.tgz", Enforcing},
		{"integrity", "npx lockfile-lint --path yarn.lock --validate-integrity", Enforcing},
		{"strict integrity", "npx lockfile-lint --path yarn.lock --validate-integrity-strict", Enforcing},
		{"package names", "npx lockfile-lint --path yarn.lock --validate-package-names", Enforcing},
		{"short https", "npx lockfile-lint -p yarn.lock -s", Enforcing},
		{"short hosts", "npx lockfile-lint -p yarn.lock -a npm yarn", Enforcing},
		{"short schemes", "npx lockfile-lint -p yarn.lock -o https:", Enforcing},
		{"short urls", "npx lockfile-lint -p yarn.lock -u https://example.com/package.tgz", Enforcing},
		{"short integrity", "npx lockfile-lint -p yarn.lock -i", Enforcing},
		{"short package names", "npx lockfile-lint -p yarn.lock -n", Enforcing},
		{"long equals", "npx lockfile-lint --path yarn.lock --allowed-hosts=npm", Enforcing},
		{"boolean equals", "npx lockfile-lint --path yarn.lock --validate-https=true", Enforcing},
		{"short equals", "npx lockfile-lint -p yarn.lock -a=npm", Enforcing},
		{"versioned runner", "npx --yes lockfile-lint@5 --path package-lock.json --type npm --validate-https --allowed-hosts npm", Enforcing},
		{"short validators", "npx lockfile-lint -p yarn.lock -s -a npm yarn", Enforcing},
		{"npm exec", "npm exec --no-install lockfile-lint -- --type npm --path package-lock.json --validate-https", Enforcing},
		{"npx offline", "npx --offline lockfile-lint --path yarn.lock -s", Enforcing},
		{"npx prefer offline", "npx --prefer-offline lockfile-lint --path yarn.lock -s", Enforcing},
		{"yarn offline", "yarn --offline lockfile-lint --path yarn.lock -s", Enforcing},
		{"bun runtime", "bunx --bun lockfile-lint --path yarn.lock -s", Enforcing},
		{"package with other runner options", "npx --package lockfile-lint@5 --prefer-offline -s lockfile-lint --path yarn.lock --validate-https", Enforcing},
		{"quoted package path", `npx --package "/tmp/tool cache/lockfile-lint" --offline lockfile-lint --path yarn.lock -s`, Enforcing},
		{"no validator", "npx lockfile-lint --path package-lock.json --type npm", Advisory},
		{"format only", "npx lockfile-lint --path package-lock.json --format plain", Advisory},
		{"empty hostname only", "npx lockfile-lint --path package-lock.json --empty-hostname false", Advisory},
		{"package aliases only", "npx lockfile-lint --path package-lock.json --allowed-package-name-aliases example", Advisory},
		{"package alias named like tool", "npx lockfile-lint --path yarn.lock --allowed-package-name-aliases lockfile-lint", Advisory},
		{"path named like tool", "npx lockfile-lint --path lockfile-lint", Advisory},
		{"yarn silent", "yarn -s lockfile-lint --path yarn.lock", Advisory},
		{"pnpm silent", "pnpm -s lockfile-lint --path yarn.lock", Advisory},
		{"runner flags before binary", "npx --yes --package=lockfile-lint@5.0.1 lockfile-lint --path package-lock.json", Advisory},
		{"package value before validator", "npx --package lockfile-lint@5 -s lockfile-lint --path yarn.lock --validate-https", Enforcing},
		{"short package value before validator", "npx -p lockfile-lint@5 -s lockfile-lint --path yarn.lock --validate-https", Enforcing},
		{"inline environment", "CI=true npx lockfile-lint --path yarn.lock -s", Enforcing},
		{"sudo", "sudo lockfile-lint --path yarn.lock -s", Enforcing},
		{"long flag suffix", "npx lockfile-lint --path yarn.lock --validate-https-extra", Advisory},
		{"short flag suffix", "npx lockfile-lint --path yarn.lock -something", Advisory},
		{"flag case", "npx lockfile-lint --path yarn.lock --VALIDATE-HTTPS", Advisory},
		{"bare", "lockfile-lint", Unknown},
		{"bare runner", "npx lockfile-lint", Unknown},
		{"bare versioned runner", "npx --yes lockfile-lint@5", Unknown},
		{"quoted binary", `"$RUNNER_TEMP/promptfoo-ci-tools/node_modules/.bin/lockfile-lint" --path yarn.lock --validate-https`, Enforcing},
		{"continued command", "npx lockfile-lint \\\n  --path package-lock.json \\\n  --validate-https", Enforcing},
		{"neighbor flag", "echo --validate-https\nnpx lockfile-lint --path package-lock.json", Advisory},
		{"following flag", "npx lockfile-lint --path package-lock.json; echo --validate-https", Advisory},
		{"one validator suffices", "npx lockfile-lint --path package-lock.json\nnpx lockfile-lint --path yarn.lock --validate-https", Enforcing},
		{"swallowed validation", "npx lockfile-lint --path package-lock.json --validate-https || true", Advisory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lockfile:
    steps:
      - run: |
          `+strings.ReplaceAll(tt.run, "\n", "\n          ")+`
`)
			assert.Equal(t, tt.want, verdicts["Supply Chain"])
			assert.NotContains(t, verdicts, "SCA")
		})
	}
}

func TestLockfileLintPackageOptionIsNotAnInvocation(t *testing.T) {
	for _, run := range []string{
		"npx --package lockfile-lint@5 other-tool",
		`npx --package "/tmp/tools/lockfile-lint@5" -s other-tool`,
		`npx --package "other lockfile-lint@5" -s other-tool`,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  check:
    steps:
      - run: `+run+`
`)
		assert.NotContains(t, verdicts, "Supply Chain", run)
	}
}

func TestLockfileLintFoldedCommand(t *testing.T) {
	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lockfile:
    steps:
      - run: >
          npx --yes lockfile-lint@5
          --path package-lock.json --type npm
          --validate-https --allowed-hosts npm
`)
	assert.Equal(t, Enforcing, verdicts["Supply Chain"])
	assert.NotContains(t, verdicts, "SCA")
}

func TestLockfileLintContinueOnErrorGradesAdvisory(t *testing.T) {
	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lockfile:
    steps:
      - run: npx lockfile-lint --path package-lock.json --validate-https
        continue-on-error: true
`)
	assert.Equal(t, Advisory, verdicts["Supply Chain"])
	assert.NotContains(t, verdicts, "SCA")
}

// Asking a linter for its version through a package runner does not run it (#607).
func TestRunnerVersionCheckIsNotALinterRun(t *testing.T) {
	grade := func(run string) map[string]Verdict {
		return gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
	}
	assert.NotContains(t, grade("npx eslint --version"), "Linter")
	assert.Contains(t, grade("npx eslint ."), "Linter")
}

// Retire.js fails on findings unless --exitwith 0 tells it not to.
func TestRetireJSExitWithZeroGradesAdvisory(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"npx retire --path dist/":              Enforcing,
		"npx retire --exitwith 1":              Enforcing,
		"npx retire --path dist/ --exitwith 0": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["SCA"], run)
	}
}

// Sobelow exits successfully on findings unless --exit is present, and
// --config may change the exit behavior via .sobelow-conf.
func TestSobelowExitFlagControlsGating(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"mix sobelow":               Advisory,
		"mix sobelow --exit":        Enforcing,
		"mix sobelow --exit medium": Enforcing,
		"mix sobelow --skip --exit": Enforcing,
		"mix sobelow --config":      Unknown,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["SAST"], run)
	}
}

// sobelow/action passes its flags input to the same scanning command.
func TestSobelowActionFlagsControlGating(t *testing.T) {
	for flags, expected := range map[string]Verdict{
		"":                 Advisory,
		"-i Config":        Advisory,
		"-i Config --exit": Enforcing,
		"--config":         Unknown,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - uses: sobelow/action@v1
        with:
          flags: "`+flags+`"
`)
		assert.Equal(t, expected, verdicts["SAST"], flags)
	}
}

// HTMLHint fails on findings by default; --warn keeps the linter but makes it
// advisory because the command exits successfully.
func TestHTMLHintWarnGradesAdvisory(t *testing.T) {
	for run, expected := range map[string]Verdict{
		`npx htmlhint "src" --config .htmlhintrc`: Enforcing,
		`npx htmlhint . --format sarif`:           Enforcing,
		`npx htmlhint --warn "src"`:               Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// PMD fails on findings by default; --no-fail-on-violation and the Maven
// failOnViolation=false properties keep the run but make it exit successfully.
func TestPMDGradesEnforcingUnlessFailOnViolationOff(t *testing.T) {
	for run, expected := range map[string]Verdict{
		`mvn -B pmd:check`:                                 Enforcing,
		`mvn pmd:check -Dpmd.failOnViolation=false`:        Advisory,
		`mvn pmd:cpd-check`:                                Enforcing,
		`mvn pmd:cpd-check -Dcpd.failOnViolation=false`:    Advisory,
		`./gradlew pmdMain`:                                Enforcing,
		`pmd check -d src -R rulesets/java/quickstart.xml`: Enforcing,
		`pmd check -d src -R rulesets/java/quickstart.xml --no-fail-on-violation`: Advisory,
		`mvn pmd:pmd`: "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		if expected == "" {
			assert.NotContains(t, verdicts, "Linter", run)
			continue
		}
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// pinact run changes workflow files by default, but --check, --diff and
// --fix=false turn unpinned actions into a failing CI check.
func TestPinactRunGradesOnlyCheckingModesAsEnforcing(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"pinact run":                      Advisory,
		"pinact run --check":              Enforcing,
		"pinact run --diff":               Enforcing,
		"pinact run --fix=false --no-api": Enforcing,
		"aqua exec -- pinact run --check": Enforcing,
		"pinact run --fix false":          Advisory,
		"pinact run --checkout-dir x":     Advisory,
		"pinact run --verify-comment":     Advisory,
		"pinact run --checkmate":          Advisory,
		"pinact run --difference":         Advisory,
		"pinact run --fix=falsehood":      Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/pinact.yml", `
on: pull_request
jobs:
  pin:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Workflow Security"], run)
	}
}

// nancy fails on findings unless --no-fail tells it not to.
func TestNancyNoFailGradesAdvisory(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"go list -json -deps ./... | nancy sleuth":           Enforcing,
		"go list -json -deps ./... | nancy sleuth --no-fail": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["SCA"], run)
	}
}

func TestReraisedFailureGradesEnforcing(t *testing.T) {
	for raise, expected := range map[string]Verdict{
		"run: exit 1":                  Enforcing,
		"run: gh issue create -t vuln": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - id: trivy
        uses: aquasecurity/trivy-action@0.28.0
        continue-on-error: true
        with:
          exit-code: "1"
      - if: steps.trivy.outcome == 'failure'
        `+raise+`
`)
		assert.Equal(t, expected, verdicts["SCA"], raise)
	}
}

// Attempts at the same tool that each run when the one before fails are one
// control, and the last one decides whether the job can pass without it (#959).
func TestRetriedStepGradesAsOneControl(t *testing.T) {
	const (
		first    = "      - id: first\n        uses: github/codeql-action/init@v4\n        continue-on-error: true\n"
		wait     = "      - if: steps.first.outcome == 'failure'\n        run: sleep 120\n"
		second   = "      - id: second\n        if: steps.first.outcome == 'failure'\n        uses: github/codeql-action/init@v4\n        continue-on-error: true\n"
		third    = "      - if: steps.second.outcome == 'failure'\n        uses: github/codeql-action/init@v4\n"
		retry    = "      - uses: github/codeql-action/init@v4\n        if: "
		trivy    = "      - id: first\n        run: trivy fs --exit-code 1 .\n        continue-on-error: true\n"
		noExit   = "      - id: first\n        run: trivy fs .\n        continue-on-error: true\n"
		again    = "      - if: steps.first.outcome == 'failure'\n        run: trivy fs --exit-code 1 .\n"
		mayFail  = "        continue-on-error: true\n"
		onPushes = "        if: github.event_name == 'push'\n"
	)
	for _, tc := range []struct {
		name, job, steps, category string
		want                       Verdict
	}{
		{"three attempts", "", first + wait + second + third, "SAST", Enforcing},
		{"the last may fail too", "", first + wait + second + third + mayFail, "SAST", Advisory},
		{"the last may fail by an expression", "", first + retry + "steps.first.outcome == 'failure'\n        continue-on-error: ${{ inputs.soft }}\n", "SAST", Unknown},
		{"another condition too", "", first + retry + "steps.first.outcome == 'failure' && github.event_name == 'push'\n", "SAST", Unknown},
		{"either condition", "", first + retry + "steps.first.outcome == 'failure' || github.event_name == 'push'\n", "SAST", Unknown},
		{"retries another tool", "", trivy + retry + "steps.first.outcome == 'failure'\n", "SAST", Unknown},
		{"conclusion is success after continue-on-error", "", first + retry + "steps.first.conclusion == 'failure'\n", "SAST", Unknown},
		{"always", "", first + retry + "always() && steps.first.outcome == 'failure'\n", "SAST", Enforcing},
		{"the first may be skipped", "", first + onPushes + retry + "steps.first.outcome == 'failure'\n", "SAST", Unknown},
		{"the job may fail", "    continue-on-error: true\n", first + second + third, "SAST", Advisory},
		{"a command", "", trivy + again, "SCA", Enforcing},
		{"the first passes on findings", "", noExit + again, "SCA", Advisory},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml",
				"on: pull_request\njobs:\n  scan:\n    runs-on: x\n"+tc.job+"    steps:\n"+tc.steps)
			assert.Equal(t, tc.want, verdicts[tc.category])
		})
	}
}

// The steps of a composite action are not linked to the attempt the action
// retries, so their own conditions still count.
func TestRetryThroughACompositeActionGradesUnknown(t *testing.T) {
	for name, step := range map[string]string{
		"condition":                  "if: github.ref == 'refs/heads/main'\n      ",
		"continue-on-error by input": "continue-on-error: ${{ github.ref != 'refs/heads/main' }}\n      ",
	} {
		t.Run(name, func(t *testing.T) {
			artifacts, err := parser.NewGithubParser().Parse(testrepo.Write(t, map[string]string{
				".github/workflows/ci.yml": "on: pull_request\njobs:\n  scan:\n    runs-on: x\n    steps:\n" +
					"      - id: first\n        run: trivy fs --exit-code 1 .\n        continue-on-error: true\n" +
					"      - if: steps.first.outcome == 'failure'\n        uses: ./.github/actions/scan\n",
				".github/actions/scan/action.yml": "runs:\n  using: composite\n  steps:\n    - " + step + "shell: bash\n      run: trivy fs --exit-code 1 .\n",
			}))
			require.NoError(t, err)
			rs, err := rules.NewRulesService()
			require.NoError(t, err)
			findings := matcher.NewMatchService().Match(artifacts, rs.GetCategoryRules("SCA"))
			assert.Equal(t, Unknown, ByCategory(findings, nil)["SCA"].Verdict)
		})
	}
}

// A { ... } group over several lines that re-raises is not a swallowed failure,
// the same as the group written on one line (#814).
func TestMultiLineGroupThatReraisesGradesEnforcing(t *testing.T) {
	for name, run := range map[string]string{
		"exit":     "black --check . || {\n            echo \"Run black to fix the formatting\"\n            exit 1\n          }",
		"false":    "black --check . || {\n            echo \"Run black\"\n            false\n          }",
		"return":   "black --check . || {\n            echo \"Run black\"\n            return 1\n          }",
		"subshell": "black --check . || (\n            echo \"Run black\"\n            exit 1\n          )",
		"one line": "black --check . || { echo \"Run black to fix the formatting\"; exit 1; }",
	} {
		t.Run(name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  fmt:
    runs-on: x
    steps:
      - run: |
          `+run+`
`)
			assert.Equal(t, Enforcing, verdicts["Linter"])
		})
	}
	for name, run := range map[string]string{
		"echo only":     "black --check . || {\n            echo \"Run black\"\n          }",
		"exit outside":  "black --check . || {\n            echo \"Run black\"\n          }\n          exit 1",
		"true in group": "black --check . || {\n            echo \"Run black\"\n            true\n          }",
	} {
		t.Run(name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  fmt:
    runs-on: x
    steps:
      - run: |
          `+run+`
`)
			assert.Equal(t, Advisory, verdicts["Linter"])
		})
	}
}

// A ; inside a quoted bash -c script does not end the outer command, so its
// || true still weakens the tool the script runs (#679).
func TestQuotedSemicolonKeepsTheOuterOr(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"bash -c 'gitleaks detect --no-git' || true":            Advisory,
		"bash -c 'gitleaks detect --no-git; echo done' || true": Advisory,
		"bash -c 'gitleaks detect --no-git; echo done'":         Enforcing,
		// A quote left open at the end of a line spans lines, so a line that
		// opens or closes it is read as unquoted, as before #679.
		"python -c \"\n          print(1)\n          \" ; gitleaks detect || true": Advisory,
		"bash -c '\n            gitleaks detect --no-git\n          ' || true":     Enforcing, // the same as main: || is on another line
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: |
          `+run+`
`)
		assert.Equal(t, expected, verdicts["Secrets Detection"], run)
	}
}

// OUT=$(tool) fails with the tool under bash -e; anything else around the
// substitution hides its exit status.
func TestCommandSubstitutionGradesByWhatKeepsTheStatus(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"OUT=$(gitleaks detect --source . 2>&1)":    Enforcing,
		"OUT=$(gitleaks detect --source .) || true": Advisory,
		"export OUT=$(gitleaks detect --source .)":  Advisory,
		`echo "$(gitleaks detect --source .)"`:      Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: |
          `+run+`
`)
		assert.Equal(t, expected, verdicts["Secrets Detection"], run)
	}
}

// With set +e a scan that is not the last command fails nothing unless its
// $? is read, and a case that lets its findings code through only reports.
func TestSetPlusEGradesLostFailuresAdvisory(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"set +e\n          gitleaks detect --source .\n          echo done":                                                        Advisory,
		"set +e\n          gitleaks detect --source .\n          rc=$?\n          exit $rc":                                        Enforcing,
		"set +e\n          gitleaks detect --source .\n          rc=$?\n          case $rc in 0|1) echo ok ;; *) exit $rc ;; esac": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: |
          `+run+`
`)
		assert.Equal(t, expected, verdicts["Secrets Detection"], run)
	}
}

// c8 wraps the test command and exits with its code, so, like nyc, it is
// graded by the workflow's triggers and the usual signals, not by a threshold.
func TestC8GradesByTriggersLikeNyc(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"npx c8 mocha":  Enforcing,
		"npx c8 report": Enforcing,
		"npx c8 --check-coverage --lines 90 npm test": Enforcing,
		"npx c8 mocha || true":                        Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  coverage:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Coverage"])
		})
	}
}

// Vale exits 1 on an error-level alert, so the command gates unless --no-exit
// turns that off. A vale sync step only downloads styles and must not make a
// job that also runs vale --no-exit look enforcing.
func TestValeCommandGradesByExitCode(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"vale docs/":                       Enforcing,
		"vale --minAlertLevel=error docs/": Enforcing,
		"vale --no-exit docs/":             Advisory,
		"vale --no-exit=true docs/":        Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  docs:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"])
		})
	}

	t.Run("sync then no-exit", func(t *testing.T) {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  docs:
    steps:
      - run: vale sync
      - run: vale --no-exit docs/
`)
		assert.Equal(t, Advisory, verdicts["Linter"])
	})
}

// vale-action ignores Vale's exit code and fails the step only with
// fail_on_error: true; fail_level: none never fails even then.
func TestValeActionFailOnErrorGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name, uses, with string
		want             Verdict
	}{
		{"default advisory", "vale-cli/vale-action@v3", "", Advisory},
		{"fail on error true", "vale-cli/vale-action@v3", "fail_on_error: true", Enforcing},
		{"fail on error false", "vale-cli/vale-action@v3", "fail_on_error: false", Advisory},
		{"fail level none", "vale-cli/vale-action@v3", "fail_on_error: true\n          fail_level: none", Advisory},
		{"fail on error expression", "vale-cli/vale-action@v3", "fail_on_error: ${{ inputs.strict }}", Unknown},
		{"former name", "errata-ai/vale-action@reviewdog", "fail_on_error: true", Enforcing},
		{"grafana wrapper", "grafana/writers-toolkit/vale-action@vale-action/v2", "fail_on_error: true", Enforcing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  docs:
    steps:
      - uses: ` + tc.uses + "\n"
			if tc.with != "" {
				workflow += "        with:\n          " + tc.with + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.want, verdicts["Linter"])
		})
	}
}

// Secretlint does not fail on findings when writing its report with --output.
func TestSecretlintOutputGradesAdvisory(t *testing.T) {
	for run, expected := range map[string]Verdict{
		`npx secretlint "**/*"`:                                          Enforcing,
		"secretlint --format sarif .":                                    Enforcing,
		`npx secretlint "**/*" --format sarif --output secretlint.sarif`: Advisory,
		"secretlint --output=report.json .":                              Advisory,
		"secretlint --output-format sarif .":                             Enforcing,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Secrets Detection"])
		})
	}
}

// Semgrep counts as secrets detection only when it names the p/secrets or
// p/gitleaks ruleset, and it fails the build only with --error.
func TestSemgrepSecretsRulesetGrading(t *testing.T) {
	for _, tt := range []struct {
		name, run     string
		secrets, sast Verdict
	}{
		{"secrets enforcing", "semgrep scan --config p/secrets --error", Enforcing, Enforcing},
		{"secrets advisory", "semgrep scan --config p/secrets", Advisory, Advisory},
		{"gitleaks enforcing", "semgrep scan --config p/gitleaks --error", Enforcing, Enforcing},
		{"ci secrets enforcing", "semgrep ci --config p/secrets", Enforcing, Enforcing},
		{"multi-line secrets enforcing", "|\n          semgrep scan \\\n            --config p/secrets \\\n            --error", Enforcing, Enforcing},
		{"other ruleset", "semgrep scan --config p/python --error", "", Enforcing},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/semgrep.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: `+tt.run+`
`)
			if tt.secrets == "" {
				assert.NotContains(t, verdicts, "Secrets Detection")
			} else {
				assert.Equal(t, tt.secrets, verdicts["Secrets Detection"])
			}
			assert.Equal(t, tt.sast, verdicts["SAST"])
		})
	}
}

// Talisman scans fail on findings, but its pre-commit hook only examines
// staged changes; --checksum merely lists .talismanrc entries.
func TestTalismanRunGrading(t *testing.T) {
	for _, tt := range []struct {
		name, run string
		want      Verdict
	}{
		{"scan", "talisman --scan", Enforcing},
		{"scan with path", "./talisman -i . --scan", Enforcing},
		{"pre-commit long flag", "./talisman --githook pre-commit", Partial},
		{"pre-commit short flag", "talisman -g pre-commit", Partial},
		{"pre-push hook", `echo "$LOCAL_REF $LOCAL_SHA $REMOTE_REF $REMOTE_SHA" | ./talisman --githook pre-push`, Enforcing},
		{"checksum", "talisman --checksum 'config/*'", ""},
		{"checksum short flag", "talisman -c=config/*", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/talisman.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: `+tt.run+`
`)
			if tt.want == "" {
				assert.NotContains(t, verdicts, "Secrets Detection")
			} else {
				assert.Equal(t, tt.want, verdicts["Secrets Detection"])
			}
		})
	}
}

// kubeconform and kubeval fail on an invalid manifest, and no flag stops
// that; only a swallowed exit status makes them advisory.
func TestKubeconformKubevalGradesEnforcing(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"helm template ci/helm-chart | kubeconform -strict -summary -": Enforcing,
		"kubeconform -strict -summary -output json manifests/":         Enforcing,
		"kubeconform -strict -ignore-missing-schemas manifests/":       Enforcing,
		"kubeconform -strict manifests/ || true":                       Advisory,
		"kubeval --strict -d k8s/":                                     Enforcing,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  validate:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["IaC Security"])
		})
	}
}

// Android Lint is the linter built into the Android Gradle plugin; a step
// that runs a lint task fails the build on findings unless continue-on-error.
func TestAndroidLintGradesEnforcing(t *testing.T) {
	for _, tt := range []struct {
		name string
		run  string
		want Verdict
	}{
		{"lint", "./gradlew lint", Enforcing},
		{"lintDebug", "./gradlew lintDebug", Enforcing},
		{"lintDebug continue-on-error", "./gradlew lintDebug\n        continue-on-error: true", Advisory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+tt.run+`
`)
			assert.Equal(t, tt.want, verdicts["Linter"])
		})
	}
}

func TestMarkdownLinkCheckGradesEnforcing(t *testing.T) {
	for _, tt := range []struct {
		name, step string
		want       Verdict
	}{
		{"command", "run: markdown-link-check ./docs", Enforcing},
		{"npx with config", "run: npx markdown-link-check -c .mlc.json README.md", Enforcing},
		{"swallowed exit status", "run: markdown-link-check ./docs || true", Advisory},
		{"tcort quiet", "uses: tcort/github-action-markdown-link-check@v1\n        with:\n          use-quiet-mode: yes", Enforcing},
		{"tcort may fail", "uses: tcort/github-action-markdown-link-check@v1\n        continue-on-error: true\n        with:\n          use-quiet-mode: yes", Advisory},
		{"gaurav-nelson quiet", "uses: gaurav-nelson/github-action-markdown-link-check@v1\n        with:\n          use-quiet-mode: yes", Enforcing},
		{"gaurav-nelson may fail", "uses: gaurav-nelson/github-action-markdown-link-check@v1\n        continue-on-error: true\n        with:\n          use-quiet-mode: yes", Advisory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  links:
    steps:
      - `+tt.step+`
`)
			assert.Equal(t, tt.want, verdicts["Linter"])
		})
	}
}

func TestMarkdownLinkCheckNamesAndPassiveCommandsDoNotCoverLinter(t *testing.T) {
	for _, tt := range []struct {
		name, workflowName, job, run string
	}{
		{"workflow name", "markdown-link-check", "checks", "echo unrelated"},
		{"job name", "CI", "markdown-link-check", "echo unrelated"},
		{"install", "CI", "checks", "npm install -g markdown-link-check@3.8.7"},
		{"sudo install", "CI", "checks", "sudo npm install -g markdown-link-check@3.8.7"},
		{"version", "CI", "checks", "markdown-link-check --version"},
		{"help", "CI", "checks", "markdown-link-check --help"},
		{"npx help", "CI", "checks", "npx --yes markdown-link-check --help"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
name: `+tt.workflowName+`
on: pull_request
jobs:
  `+tt.job+`:
    steps:
      - run: `+tt.run+`
`)
			assert.NotContains(t, verdicts, "Linter")
		})
	}
}

func TestTalismanActionsGradeEnforcing(t *testing.T) {
	for _, action := range []string{
		"carhartl/talisman-secrets-scan-action@v1.4.0",
		"digitalservicebund/talisman-secrets-scan-action@0123456789abcdef0123456789abcdef01234567",
	} {
		t.Run(action, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/talisman.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - uses: `+action+`
`)
			assert.Equal(t, Enforcing, verdicts["Secrets Detection"])
		})
	}
}

func TestPolarisAuditGradesExitCodeSettings(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"polaris audit --audit-path deploy/":                                Advisory,
		"polaris audit --set-exit-code-on-danger --audit-path deploy/":      Enforcing,
		"polaris audit --set-exit-code-on-danger=true":                      Enforcing,
		"polaris audit --set-exit-code-below-score=90":                      Enforcing,
		"polaris audit --set-exit-code-on-danger=false":                     Advisory,
		"polaris audit --set-exit-code-below-score ${{ inputs.min_score }}": Unknown,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/polaris.yml", `
on: pull_request
jobs:
  audit:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["IaC Security"], run)
		})
	}
}

// The kubeconform image run as a docker:// step enforces unless the step
// may fail.
func TestKubeconformDockerStepGradesEnforcing(t *testing.T) {
	for extra, expected := range map[string]Verdict{
		"":                                  Enforcing,
		"\n        continue-on-error: true": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/kubeconform.yml", `
on: pull_request
jobs:
  validate:
    steps:
      - uses: docker://ghcr.io/yannh/kubeconform:v0.8.0
        with:
          args: -strict k8s/`+extra+`
`)
		assert.Equal(t, expected, verdicts["IaC Security"], extra)
	}
}

func TestSQLFluffNoFailGradesAdvisory(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"sqlfluff lint models/":                             Enforcing,
		"sqlfluff lint models/ --nofail":                    Advisory,
		"python -m sqlfluff lint --nofail --dialect ansi .": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestDockleCliAndActionExitCodes(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"dockle --input image.tar":                              Advisory,
		"dockle --exit-code 1 myapp:latest":                     Enforcing,
		"dockle --exit-code=0 myapp:latest":                     Advisory,
		"docker run --rm goodwithtech/dockle -c 1 myapp:latest": Enforcing,
		"docker run --rm goodwithtech/dockle -c 0 myapp:latest": Advisory,
		"dockle --exit-code ${{ inputs.code }} myapp:latest":    Unknown,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["IaC Security"], run)
	}
	for input, expected := range map[string]Verdict{
		"": Enforcing,
		"\n        with:\n          exit-code: '0'": Advisory,
		"\n        with:\n          exit-code: '1'": Enforcing,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - uses: goodwithtech/dockle-action@main`+input+`
`)
		assert.Equal(t, expected, verdicts["IaC Security"], input)
	}
}

// Pulling the image is not a scan, so a pull step alone covers nothing.
func TestDocklePullIsNotAScan(t *testing.T) {
	for _, run := range []string{"docker pull goodwithtech/dockle", "docker image pull goodwithtech/dockle:v0.4.15", "podman pull goodwithtech/dockle:latest"} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: `+run+`
`)
		assert.NotContains(t, verdicts, "IaC Security", run)
	}
}

// CIFuzz fails on a crash unless dry-run tells it only to report.

// CIFuzz fails on a crash unless dry-run tells it only to report.
func TestCIFuzzDryRunGradesAdvisory(t *testing.T) {
	for with, expected := range map[string]Verdict{
		"": Enforcing,
		"\n        with:\n          dry-run: true": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/cifuzz.yml", `
on: pull_request
jobs:
  fuzz:
    steps:
      - uses: google/oss-fuzz/infra/cifuzz/actions/run_fuzzers@master`+with+`
`)
		assert.Equal(t, expected, verdicts["SAST"], with)
	}
}

func TestMobsfscanGradesSAST(t *testing.T) {
	runWorkflow := func(run string) string {
		return `
on: pull_request
jobs:
  scan:
    steps:
      - run: ` + run + `
`
	}
	for run, expected := range map[string]Verdict{
		"mobsfscan .": Enforcing,
		"mobsfscan . --sarif -o out.sarif --no-fail":                Advisory,
		"mobsfscan . --sarif -o out.sarif --no-fail --exit-warning": Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", runWorkflow(run))
			assert.Equal(t, expected, verdicts["SAST"], run)
		})
	}

	// The advisory repair must tell the user to drop the weakening flag.
	assessments := gradeFileAssessments(t, parser.NewGithubParser(), ".github/workflows/ci.yml", runWorkflow("mobsfscan . --no-fail"))
	assert.Contains(t, assessments["SAST"].Repair, "remove `--no-fail`", "repair")

	// pip install only installs the tool, so it is not a SAST control.
	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", runWorkflow("pip install mobsfscan"))
	assert.NotContains(t, verdicts, "SAST", "pip install")

	verdicts = gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - uses: MobSF/mobsfscan@main
        with:
          args: '. --json'
`)
	assert.Equal(t, Enforcing, verdicts["SAST"], "action")
}

// -Dmaven.test.failure.ignore lets mvn exit 0 on failing tests (#861).
func TestMavenTestFailureIgnoreGradesAdvisory(t *testing.T) {
	workflow := func(run string) string {
		return "on: pull_request\njobs:\n  build:\n    steps:\n      - run: " + run + "\n"
	}
	for run, expected := range map[string]Verdict{
		"mvn -B test": Enforcing,
		"mvn -B test -Dmaven.test.failure.ignore=true":               Advisory,
		"./mvnw verify -Dmaven.test.failure.ignore":                  Advisory,
		`mvn test "-Dmaven.test.failure.ignore=true"`:                Advisory,
		"mvn -Dmaven.test.failure.ignore=true -B test":               Advisory,
		"mvn test -Dmaven.test.failure.ignore=false":                 Enforcing,
		"mvn test -Dmaven.test.failure.ignored=true":                 Enforcing,
		"mvn test -Dmaven.test.failure.ignore=true && go test ./...": Enforcing,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow(run))
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}

	for run, flag := range map[string]string{
		"mvn -B test -Dmaven.test.failure.ignore=true": "-Dmaven.test.failure.ignore=true",
		"./mvnw verify -Dmaven.test.failure.ignore":    "-Dmaven.test.failure.ignore",
		"mvn -Dmaven.test.failure.ignore=true -B test": "-Dmaven.test.failure.ignore=true",
	} {
		repair := gradeFileAssessments(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow(run))["Unit Tests"].Repair
		assert.Contains(t, repair, "remove `"+flag+"`", run)
		assert.NotContains(t, repair, "`mvn", run)
	}
}

func TestVultureGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"vulture src tests --min-confidence 80":           Enforcing,
		"uv run vulture --min-confidence 100 .":           Enforcing,
		"vulture --min-confidence 100 apifuzzer/ || true": Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"], run)
		})
	}
}

func TestPySentryGradesCorrectly(t *testing.T) {
	cases := []struct {
		step     string
		expected Verdict
	}{
		{"run: uvx pysentry-rs", Enforcing},
		{"run: pysentry-rs --fail-on critical", Enforcing},
		{"uses: nyudenkov/pysentry@v0.5.1", Enforcing},
		{"run: uvx pysentry-rs || true", Advisory},
	}
	for _, tc := range cases {
		t.Run(tc.step, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  sca:
    steps:
      - `+tc.step+`
`)
			assert.Equal(t, tc.expected, verdicts["SCA"], tc.step)
		})
	}
}

func TestInterrogateGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"interrogate -v --fail-under 80 mmengine":                       Enforcing,
		"uv run --with interrogate interrogate --config=pyproject.toml": Enforcing,
		"pipx run interrogate -v .":                                     Enforcing,
		"interrogate -f 33.0 sycret":                                    Enforcing,
		"interrogate --fail-under 0.5 src":                              Enforcing,
		"interrogate --fail-under 0 src":                                Advisory,
		"interrogate --fail-under=0 src":                                Advisory,
		"interrogate -f 0 src":                                          Advisory,
		"interrogate -f0 src":                                           Advisory,
		"interrogate --fail-under 0.0 src":                              Advisory,
		"interrogate huixiangdou -v || true":                            Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"], run)
		})
	}
}

func TestInterrogateActionFailUnderGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default is enforcing", expected: Enforcing},
		{name: "fail-under 0 is advisory", input: "fail-under: '0'", expected: Advisory},
		{name: "fail-under 95 is enforcing", input: "fail-under: 95", expected: Enforcing},
		{name: "expression is unknown", input: "fail-under: ${{ inputs.fail-under }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  docstrings:
    steps:
      - uses: JackMcKew/python-interrogate-check@main
        with:
          path: braces
`
			if tc.input != "" {
				workflow += "          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

// Scalafix's --check fails the run on a pending rewrite. Without it rewrites
// are applied and only a linter rule in .scalafix.conf can fail the run, which
// the command doesn't show, so it is unknown.
func TestScalafixCheckGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		`sbt "scalafixAll --check"`:                                Enforcing,
		`sbt 'rootJVM/scalafixAll --check'`:                        Enforcing,
		`sbt "Test / scalafix --test"`:                             Enforcing,
		"sbt scalafixCheckAll":                                     Enforcing,
		"./mill __.fix --check":                                    Enforcing,
		"./mill -i __.fix --check":                                 Enforcing,
		"scalafix --check --syntactic src":                         Enforcing,
		"cs launch scalafix -- --check":                            Enforcing,
		`sbt "scalafixAll --check" || true`:                        Advisory,
		"sbt scalafixAll":                                          Unknown,
		`sbt "scalafixAll RemoveUnused"`:                           Unknown,
		`sbt "scalafixAll" "test --check"`:                         Unknown,
		"./mill __.fix":                                            Unknown,
		"./mill __.fix + __.test --check":                          Unknown,
		"scalafix --rules OrganizeImports":                         Unknown,
		"./mill 'core[2.13.16].fix' --check":                       Enforcing,
		`./mill "__.fix" --check`:                                  Enforcing,
		"|\n          sbt \\\n            \"scalafixAll --check\"": Enforcing,
		"|\n          cd scalafix\n          sbt test":             "",
		"cd modules/scalafix && sbt test":                          "",
		"git clone https://github.com/scalacenter/scalafix":        "",
		"./mill __.test | tee scalafix":                            "",
		"mvn -pl mill fix":                                         "",
		"make -C mill fix":                                         "",
		"./mill __.compile fix":                                    "",
		"./mill resolve __.fix":                                    "",
		"./mill __.test 2>&1 > fix":                                "",
		`'nix develop .#${{ matrix.java }} -c sbt ''project ${{ matrix.project }}'' ''++ ${{ matrix.scala }}'' ''scalafixAll --check'''`: Enforcing,
		`timeout 30m sbt "scalafixAll --check"`:    Enforcing,
		"cs launch scalafix:0.14.3 -- --check src": Enforcing,
		"./mill -j 4 __.fix --check":               Enforcing,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"], run)
		})
	}
}

// awesome_bot exits 1 on a dead or duplicate link; no flag makes it exit 0.
func TestAttwGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"npx @arethetypeswrong/cli --pack .":                                   Enforcing,
		"attw --pack . --format json":                                          Enforcing,
		"pnpm exec attw ./package.tgz --format table --ignore-rules false-esm": Enforcing,
		"attw --pack . --profile node16":                                       Enforcing,
		"bunx attw package.tgz || true":                                        Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  package:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"], run)
		})
	}
}

func TestAwesomeBotGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"awesome_bot README.md --allow-dupe --allow-redirect": Enforcing,
		"awesome_bot README.md --skip-save-results":           Enforcing,
		"awesome_bot README.md --allow-ssl || true":           Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  links:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"], run)
		})
	}

	for extra, expected := range map[string]Verdict{
		"":                                  Enforcing,
		"\n        continue-on-error: true": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  links:
    steps:
      - uses: docker://dkhamsing/awesome_bot:1.20.0
        with:
          args: --allow-dupe README.md`+extra+`
`)
		assert.Equal(t, expected, verdicts["Linter"], extra)
	}
}

// publint exits 1 on packaging errors; --strict makes warnings fail too, and
// --level only filters what is printed.
func TestPublintGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"npx publint":                      Enforcing,
		"npx publint --strict":             Enforcing,
		"npx publint --level=error":        Enforcing,
		"pnpm exec publint --pack false .": Enforcing,
		"npx publint || true":              Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  package:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"], run)
		})
	}
}

func TestVultureActionGradesEnforcing(t *testing.T) {
	for _, with := range []string{
		"",
		"\n        with:\n          args: '--min-confidence 80'",
	} {
		t.Run(with, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - uses: gtkacz/vulture-action@1.0.0`+with+`
`)
			assert.Equal(t, Enforcing, verdicts["Linter"])
		})
	}
}

func TestLegacyLinterActionsGradeEnforcing(t *testing.T) {
	for _, uses := range []string{
		"github/super-linter/slim@v4",
		"github/super-linter@v4.9.7",
		"megalinter/megalinter/flavors/go@v8.4.2",
		"nvuillam/mega-linter@v4",
		"docker://ghcr.io/github/super-linter:slim-v4",
	} {
		t.Run(uses, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - uses: `+uses+`
`)
			assert.Equal(t, Enforcing, verdicts["Linter"])
		})
	}
}

func TestLegacyLinterShellSteps(t *testing.T) {
	t.Run("Docker invocation grades enforcing", func(t *testing.T) {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: docker run --env-file ".github/super-linter.env" ghcr.io/github/super-linter:slim-v4
`)
		assert.Equal(t, Enforcing, verdicts["Linter"])
	})

	t.Run("config-only step has no linter verdict", func(t *testing.T) {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: grep -v '^#' .github/super-linter.env >> "$GITHUB_ENV"
`)
		assert.NotContains(t, verdicts, "Linter")
	})
}

// cargo-machete exits 1 on findings, and --fix still reports what it found.
func TestCargoMacheteGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"cargo machete":       Enforcing,
		"cargo machete --fix": Enforcing,
		"cargo machete --with-metadata --skip-target-dir": Enforcing,
		"cargo-machete --json":                            Enforcing,
		"cargo machete --fix || true":                     Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"], run)
		})
	}
}

func TestDeptryGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"uvx deptry .":         Enforcing,
		"uvx deptry . || true": Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"], run)
		})
	}
}

// cargo-udeps exits 1 on findings and errors on a stable toolchain.
func TestCargoUdepsGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"cargo +nightly udeps --all-targets":      Enforcing,
		"cargo udeps --all-targets --output json": Enforcing,
		"cargo udeps --all-targets || true":       Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"], run)
		})
	}
}

// cargo-shear exits 1 on findings, including the ones --fix removes.
func TestCargoShearGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"cargo shear":                                           Enforcing,
		"cargo shear --deny-warnings":                           Enforcing,
		"cargo shear --fix":                                     Enforcing,
		"cargo shear || true":                                   Advisory,
		"cargo shear --format=json > shear-results.json":        Enforcing,
		"uv run --only-group check cargo-shear --deny-warnings": Enforcing,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["Linter"], run)
		})
	}
}

// The cargo-machete action runs the binary, which fails on findings.
func TestCargoMacheteActionGradesCorrectly(t *testing.T) {
	for with, expected := range map[string]Verdict{
		"": Enforcing,
		"\n        with:\n          args: --fix --with-metadata": Enforcing,
		"\n        continue-on-error: true":                      Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/cargo-machete.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - uses: bnjbvr/cargo-machete@v0.9.2`+with+`
`)
		assert.Equal(t, expected, verdicts["Linter"], with)
	}
}

func TestGradleWrapperValidationGradesEnforcing(t *testing.T) {
	for _, tc := range []struct {
		name, action, inputs string
	}{
		{"current", "gradle/actions/wrapper-validation@v6", ""},
		{"minimum-zero", "gradle/actions/wrapper-validation@v6", "\n        with:\n          min-wrapper-count: 0"},
		{"snapshots", "gradle/actions/wrapper-validation@v6", "\n        with:\n          allow-snapshots: true"},
		{"allow-checksums", "gradle/actions/wrapper-validation@v6", "\n        with:\n          allow-checksums: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'"},
		{"legacy", "gradle/wrapper-validation-action@v1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  wrapper:
    steps:
      - uses: `+tc.action+tc.inputs+`
`)
			assert.Equal(t, Enforcing, verdicts["Supply Chain"])
		})
	}
}

// gh-action-pypi-publish attests only through trusted publishing to PyPI.
func TestPypiPublishAttestsOnlyThroughTrustedPublishing(t *testing.T) {
	for step, attests := range map[string]bool{
		"uses: pypa/gh-action-pypi-publish@release/v1":                                                                         true,
		"uses: pypa/gh-action-pypi-publish@release/v1\n        with:\n          attestations: false":                           false,
		"uses: pypa/gh-action-pypi-publish@release/v1\n        with:\n          password: ${{ secrets.PYPI }}":                 false,
		"uses: pypa/gh-action-pypi-publish@release/v1\n        with:\n          repository-url: https://test.pypi.org/legacy/": false,
		"uses: sigstore/gh-action-sigstore-python@v3.5.0\n        with:\n          inputs: ./dist/*.whl":                       true,
		"run: python -m sigstore sign dist/*.whl":                                                                              true,
	} {
		t.Run(step, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/publish.yml", `
on: release
jobs:
  publish:
    steps:
      - `+step+`
`)
			if attests {
				assert.Equal(t, Enforcing, verdicts["Supply Chain"])
			} else {
				assert.NotContains(t, verdicts, "Supply Chain")
			}
		})
	}
}

// br hunt exits 10 on a listed package, and the Action fails the job then
// whatever fail-on or mode says; only continue-on-error or || true weaken it.
func TestBlastradiusGradesEnforcing(t *testing.T) {
	for step, expected := range map[string]Verdict{
		"run: br hunt npm:evil-dep@1.2.3 --path . --fail-if found":                                       Enforcing,
		"run: npx -y @jondot/blastradius hunt GHSA-xxxx-xxxx-xxxx --path .":                              Enforcing,
		"run: br hunt npm:evil-dep@1.2.3 --path . || true":                                               Advisory,
		"uses: jondot/blastradius@v1\n        with:\n          indicators: npm:evil-dep@1.2.3":           Enforcing,
		"uses: jondot/blastradius@v1\n        with:\n          fail-on: found\n          mode: advisory": Enforcing,
		"uses: jondot/blastradius@v1\n        continue-on-error: true":                                   Advisory,
	} {
		t.Run(step, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - `+step+`
`)
			assert.Equal(t, expected, verdicts["SCA"])
		})
	}
}

// stroq inspect and its Action exit 1 on findings unless fail-on is none; vet never fails on them.
func TestStroqGradesByFailOn(t *testing.T) {
	for step, expected := range map[string]Verdict{
		"run: npx stroq inspect --sarif .":                                                  Enforcing,
		"run: npx @stroq/cli@0.32.0 inspect --changed-from HEAD^1 --format github .":        Enforcing,
		"run: npx stroq inspect --sarif . --fail-on none":                                   Advisory,
		"run: npx stroq inspect --sarif . > stroq.sarif || [ $? -eq 1 ]":                    Advisory,
		"run: npx @stroq/cli vet --from .claude/skills/deploy":                              Advisory,
		"run: stroq vet $(ls -d skills/*)":                                                  Advisory,
		"run: stroq vet ${{ matrix.skill }}":                                                Advisory,
		"uses: AGGIB/stroq-action@v1":                                                       Enforcing,
		"uses: AGGIB/stroq-action@v1\n        with:\n          fail-on: none":               Advisory,
		"uses: AGGIB/stroq-action@v1\n        with:\n          fail-on: ${{ inputs.mode }}": Unknown,
	} {
		t.Run(step, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - `+step+`
`)
			assert.Equal(t, expected, verdicts["Agent Skill Security"])
		})
	}
}

// HOL AI Plugin Scanner's action exits 0 on findings unless min_score or
// fail_on_severity can fail the job. Each input has its own rule, and both
// rules name one tool, so setting either input is enough.
func TestHOLPluginScannerGradesByInputs(t *testing.T) {
	for step, expected := range map[string]Verdict{
		"uses: hashgraph-online/ai-plugin-scanner-action@v1":                                                        Advisory,
		"uses: hashgraph-online/ai-plugin-scanner-action@v1\n        with:\n          min_score: 80":                Enforcing,
		"uses: hashgraph-online/ai-plugin-scanner-action@v1\n        with:\n          min_score: \"0\"":             Advisory,
		"uses: hashgraph-online/ai-plugin-scanner-action@v1\n        with:\n          fail_on_severity: high":       Enforcing,
		"uses: hashgraph-online/ai-plugin-scanner-action@v1\n        with:\n          fail_on_severity: none":       Advisory,
		"uses: hashgraph-online/ai-plugin-scanner-action@v1\n        with:\n          fail_on_severity: medium":     Enforcing,
		"uses: hashgraph-online/ai-plugin-scanner-action@v1\n        with:\n          fail_on_severity: HIGH":       Enforcing,
		"uses: hashgraph-online/ai-plugin-scanner-action@v1\n        with:\n          min_score: ${{ inputs.min }}": Unknown,
		// One input left off and the other set to fail.
		"uses: hashgraph-online/ai-plugin-scanner-action@v1\n        with:\n          min_score: \"0\"\n          fail_on_severity: high": Enforcing,
		"uses: hashgraph-online/ai-plugin-scanner-action@v1\n        with:\n          min_score: 80\n          fail_on_severity: none":    Enforcing,
	} {
		t.Run(step, func(t *testing.T) {
			assessment := gradeFileAssessments(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - `+step+`
`)["Agent Skill Security"]
			assert.Equal(t, expected, assessment.Verdict)
			require.Len(t, assessment.Tools, 1)
			assert.Equal(t, "HOL AI Plugin Scanner", assessment.Tools[0].Name)
			assert.Equal(t, expected, assessment.Tools[0].Verdict)
		})
	}
}

// Coverity Scan analyses the upload on its own server, so findings never fail the job.
func TestCoverityIsAdvisory(t *testing.T) {
	grade := func(t *testing.T, trigger, step string) Verdict {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: `+trigger+`
jobs:
  coverity:
    steps:
      - `+step+`
`)
		return verdicts["SAST"]
	}
	for step, expected := range map[string]Verdict{
		"run: cov-build --dir cov-int make":                                      Advisory,
		"run: cov-analysis-linux64/bin/cov-build --dir cov-int make":             Advisory,
		"run: cov-build.exe --dir cov-int msbuild rufus.sln /m":                  Advisory,
		"run: coverity capture --project-dir ./ --dir cov-int --language python": Advisory,
		"uses: vapier/coverity-scan-action@v1":                                   Advisory,
		"uses: vapier/coverity-scan-action@v1\n        with:\n          email: ${{ secrets.COVERITY_SCAN_EMAIL }}\n          token: ${{ secrets.COVERITY_SCAN_TOKEN }}\n          command: make -j4": Advisory,
		"uses: vapier/coverity-scan-action@v1\n        with:\n          dry_run: true":                                                                                                               Advisory,
		"uses: vapier/coverity-scan-action@v1\n        with:\n          dry_run: ${{ inputs.dry }}":                                                                                                  Advisory,
		"run: cov-configure --gcc": Verdict(""),
	} {
		t.Run(step, func(t *testing.T) {
			assert.Equal(t, expected, grade(t, "pull_request", step))
		})
	}
	t.Run("on push", func(t *testing.T) {
		assert.Equal(t, Advisory, grade(t, "push", "run: cov-build --dir cov-int make"))
	})
}

// ironheights scan and its action fail on findings; the action's threatmodel mode scans no skills.
func TestIronheightsGradesByMode(t *testing.T) {
	for step, expected := range map[string]Verdict{
		"run: npx --yes ironheights@0.37.0 scan .":                                                                                  Enforcing,
		"run: npx --yes ironheights@0.37.0 scan . --fail-on critical":                                                               Enforcing,
		"run: npx --yes ironheights@0.37.0 scan . || true":                                                                          Advisory,
		"uses: Frank-Masciopinto/ironheights@v0.37.0\n        with:\n          version: 0.37.0":                                     Enforcing,
		"uses: Frank-Masciopinto/ironheights@v0.37.0\n        with:\n          version: 0.37.0\n          mode: both":               Enforcing,
		"uses: Frank-Masciopinto/ironheights@v0.37.0\n        with:\n          version: 0.37.0\n          mode: threatmodel":        Advisory,
		"uses: Frank-Masciopinto/ironheights@v0.37.0\n        with:\n          version: 0.37.0\n          mode: ${{ inputs.mode }}": Unknown,
	} {
		t.Run(step, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - `+step+`
`)
			assert.Equal(t, expected, verdicts["Agent Skill Security"])
		})
	}
}

// A step is weakened only when every run of the tool in it is. kolide/launcher
// gates on the first govulncheck and re-runs it with -format json to print.
func TestWeakenedOnlyWhenEveryRunIs(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"if govulncheck -C . ./...; then\n  exit 0\nfi\ngovulncheck -C . -format json ./... > govulncheck.json\nexit 1": Enforcing,
		"govulncheck -format sarif ./... > a.sarif\ngovulncheck -json ./... > b.json":                                   Advisory,
		"trivy fs --exit-code 0 --format sarif -o t.sarif .\ntrivy fs --exit-code 1 --severity HIGH .":                  Enforcing,
		"trivy fs --exit-code 0 .": Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: |
          `+strings.ReplaceAll(run, "\n", "\n          ")+`
`)
			assert.Equal(t, expected, verdicts["SCA"])
		})
	}
}

// GuardDog reports findings without failing unless explicitly asked to fail.
func TestGuardDogExitsZeroUnlessFindingFlag(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"uvx guarddog pypi verify requirements.txt --exit-non-zero-on-finding":         Enforcing,
		"uvx guarddog@2.8.0 pypi verify requirements.txt --exit-non-zero-on-finding":   Enforcing,
		"guarddog npm scan express --exit-non-zero-on-finding":                         Enforcing,
		"guarddog npm scan express":                                                    Advisory,
		"guarddog github_action verify .github/workflows/ci.yml --output-format sarif": Advisory,
		"docker run --rm ghcr.io/datadog/guarddog:latest pypi scan requests":           Advisory,
		"guarddog npm scan express --exit-non-zero-on-finding-extra":                   Advisory,
		"guarddog npm scan express ${{ inputs.args }}":                                 Unknown,
		"guarddog npm scan express --exit-non-zero-on-finding || true":                 Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, expected, verdicts["SCA"])
		})
	}
}

// A dependency scan on push runs after merge, so it cannot fully gate changes.
func TestGuardDogPushOnlyGradesPartial(t *testing.T) {
	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/guarddog.yml", `
name: GuardDog
on: push
jobs:
  scan:
    steps:
      - run: guarddog npm scan express --exit-non-zero-on-finding
`)
	assert.Equal(t, Partial, verdicts["SCA"])
	assert.NotContains(t, verdicts, "Supply Chain")
}

func TestFlawfinderExitsZeroUnlessErrorLevel(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"flawfinder --error-level=4 src/":                      Enforcing,
		"pipx run flawfinder --error-level 1 lib/":             Enforcing,
		"flawfinder --minlevel 3 --sarif . > flawfinder.sarif": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  scan:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["SAST"], run)
	}
}

// The action only reports without --error-level, even in the starter workflow
// named flawfinder: neither the workflow name nor the SARIF upload is a gate.
func TestFlawfinderActionWithoutErrorLevelGradesAdvisory(t *testing.T) {
	for path, workflow := range map[string]string{
		".github/workflows/ci.yml": `
name: ci
on: pull_request
jobs:
  scan:
    steps:
      - uses: david-a-wheeler/flawfinder@8e4a779ad59dbfaee5da586aa9210853b701959c
        with:
          arguments: '--sarif ./'
          output: 'flawfinder_results.sarif'
`,
		".github/workflows/flawfinder.yml": `
name: flawfinder
on:
  push:
    branches: [main]
  pull_request:
    branches: [main]
jobs:
  flawfinder:
    name: Flawfinder
    runs-on: ubuntu-latest
    steps:
      - name: Checkout code
        uses: actions/checkout@v4
      - name: flawfinder_scan
        uses: david-a-wheeler/flawfinder@8e4a779ad59dbfaee5da586aa9210853b701959c
        with:
          arguments: '--sarif ./'
          output: 'flawfinder_results.sarif'
      - name: Upload analysis results to GitHub Security tab
        uses: github/codeql-action/upload-sarif@v3
        with:
          sarif_file: flawfinder_results.sarif
`,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), path, workflow)
		assert.Equal(t, Advisory, verdicts["SAST"], path)
	}
}

func TestFlawfinderActionArguments(t *testing.T) {
	tests := []struct {
		name     string
		event    string
		options  string
		expected Verdict
	}{
		{"error level with equals", "pull_request", "        with:\n          arguments: '--error-level=4 --sarif ./'\n", Enforcing},
		{"error level with space", "pull_request", "        with:\n          arguments: '--error-level 4 --sarif ./'\n", Enforcing},
		{"no arguments", "pull_request", "", Advisory},
		{"empty arguments", "pull_request", "        with:\n          arguments: ''\n", Advisory},
		{"another input", "pull_request", "        with:\n          output: '--error-level=4.sarif'\n", Advisory},
		{"expression", "pull_request", "        with:\n          arguments: ${{ inputs.args }}\n", Unknown},
		{"conditional flag", "pull_request", "        with:\n          arguments: ${{ inputs.fail && '--error-level=4' || '--sarif ./' }}\n", Unknown},
		{"push only", "push", "        with:\n          arguments: '--error-level=4'\n", Partial},
		{"continue on error", "pull_request", "        continue-on-error: true\n        with:\n          arguments: '--error-level=4'\n", Advisory},
		{"condition", "pull_request", "        if: github.event_name == 'pull_request'\n        with:\n          arguments: '--error-level=4'\n", Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/flawfinder.yml", `
name: flawfinder
on: `+tt.event+`
jobs:
  scan:
    steps:
      - uses: david-a-wheeler/flawfinder@8e4a779ad59dbfaee5da586aa9210853b701959c
`+tt.options)
			assert.Equal(t, tt.expected, verdicts["SAST"])
		})
	}
}

// fossa analyze only uploads its results, whatever it finds; fossa test is the
// command that fails on a policy issue.
func TestFossaExitsZeroUnlessTest(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"fossa test":                      Enforcing,
		"fossa test --timeout 600":        Enforcing,
		"fossa container test redis:7":    Enforcing,
		"fossa analyze && fossa test":     Enforcing,
		"fossa analyze":                   Advisory,
		"fossa analyze --branch main":     Advisory,
		"fossa container analyze redis:7": Advisory,
		"fossa report attribution --json": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  licenses:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["License Compliance"], run)
	}
}

// fossas/fossa-action only analyses unless run-tests is true.
func TestFossaActionRunTests(t *testing.T) {
	tests := []struct {
		name     string
		options  string
		expected Verdict
	}{
		{"run tests", "        with:\n          run-tests: true\n", Enforcing},
		{"run tests quoted", "        with:\n          run-tests: 'true'\n", Enforcing},
		{"no inputs", "", Advisory},
		{"api key only", "        with:\n          api-key: ${{ secrets.FOSSA_API_KEY }}\n", Advisory},
		{"tests off", "        with:\n          run-tests: false\n", Advisory},
		{"expression", "        with:\n          run-tests: ${{ inputs.x }}\n", Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/licenses.yml", `
name: licenses
on: pull_request
jobs:
  scan:
    steps:
      - uses: fossas/fossa-action@29693cc50323968e039056be419b32989fc5880c
`+tt.options)
			assert.Equal(t, tt.expected, verdicts["License Compliance"])
		})
	}
}

// A workflow named after FOSSA is matched by its name too, which must not hide
// what the action in it does.
func TestFossaActionInWorkflowNamedFossa(t *testing.T) {
	for options, expected := range map[string]Verdict{
		"        with:\n          run-tests: true\n": Enforcing,
		"        with:\n          api-key: abc\n":    Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/fossa.yml", `
name: FOSSA
on: pull_request
jobs:
  fossa:
    steps:
      - uses: fossas/fossa-action@29693cc50323968e039056be419b32989fc5880c
`+options)
		assert.Equal(t, expected, verdicts["License Compliance"], options)
	}
}

func TestStyLuaExitsZeroUnlessCheck(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"stylua --check .":                        Enforcing,
		"stylua -c src/":                          Enforcing,
		"npx @johnnymorganz/stylua-bin --check .": Enforcing,
		"stylua .":                                Advisory,
		"stylua --verify lua/":                    Advisory,
		// The pre-commit wrapper marks a hook command; pre-commit fails a hook that changes a file.
		"ZANADIR_PRECOMMIT_HOOK=1 stylua .":        Enforcing,
		"CI=1 ZANADIR_PRECOMMIT_HOOK=1 stylua .":   Enforcing,
		"stylua --glob ZANADIR_PRECOMMIT_HOOK=1 .": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// swift-format prints lint findings as warnings and exits 0, so only --strict
// makes the step fail. It is also run as "swift format" from the toolchain.
func TestSwiftFormatExitsZeroUnlessStrict(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"swift-format lint --strict -r Sources":   Enforcing,
		"xcrun swift-format lint -s -p -r .":      Enforcing,
		"swift format lint --strict -r .":         Enforcing,
		"swift-format lint --recursive .":         Advisory,
		"swift format lint -r .":                  Advisory,
		"swift-format lint --strict -r . || true": Advisory,
		"swift-format format --in-place -r .":     "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// SwiftFormat is the other tool: --lint fails on its own and --lenient is what
// stops it, while --strict makes an ordinary rewriting run fail as well.
func TestSwiftFormatLintAndLenient(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"swiftformat --lint .":          Enforcing,
		"mint run swiftformat --lint .": Enforcing,
		"swiftformat . --strict":        Enforcing,
		`swift run swiftformat --lint . || (echo "run swiftformat ."; exit 1)`: Enforcing,
		"swiftformat --lint --lenient .":                                       Advisory,
		"swiftformat --lint . || true":                                         Advisory,
		"swiftformat .":                                                        "",
		"swiftformat --dryrun .":                                               "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestStyLuaActionArgs(t *testing.T) {
	tests := []struct {
		name     string
		options  string
		expected Verdict
	}{
		{"check", "        with:\n          args: --check .\n", Enforcing},
		{"check after other flags", "        with:\n          args: --color always --check .\n", Enforcing},
		{"formats only", "        with:\n          args: .\n", Advisory},
		{"install only", "        with:\n          args: false\n", Advisory},
		{"no args", "", Advisory},
		{"expression", "        with:\n          args: ${{ inputs.args }}\n", Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - uses: JohnnyMorganz/stylua-action@v5
`+tt.options)
			assert.Equal(t, tt.expected, verdicts["Linter"])
		})
	}
}

// bufActionWorkflow builds a one-step buf-action workflow whose sibling check
// is disabled by disabledInput, appending input when set, so a suite can grade
// one of the action's two checks in isolation.
func bufActionWorkflow(disabledInput, input string) string {
	workflow := `on: pull_request
jobs:
  lint:
    steps:
      - uses: bufbuild/buf-action@v1
        with:
          ` + disabledInput + `
`
	if input != "" {
		workflow += "          " + input + "\n"
	}
	return workflow
}

func TestBufActionLintInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default lint is enforcing", expected: Enforcing},
		{name: "lint disabled is advisory", input: "lint: false", expected: Advisory},
		{name: "expression is unknown", input: "lint: ${{ inputs.lint }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// breaking: false disables the sibling buf breaking check so this
			// suite grades buf lint behavior strictly in isolation.
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", bufActionWorkflow("breaking: false", tc.input))
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

func TestBufActionBreakingInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default breaking is enforcing", expected: Enforcing},
		{name: "breaking disabled is advisory", input: "breaking: false", expected: Advisory},
		{name: "expression is unknown", input: "breaking: ${{ inputs.breaking }}", expected: Unknown},
		{name: "setup_only expression is unknown", input: "setup_only: ${{ inputs.setup_only }}", expected: Unknown},
		// The other buf-action inputs never weaken the breaking check, even
		// when a runtime expression sets them.
		{name: "breaking_against expression cannot weaken", input: "breaking_against: ${{ inputs.breaking_against }}", expected: Enforcing},
		{name: "breaking_against_registry expression cannot weaken", input: "breaking_against_registry: ${{ inputs.breaking_against_registry }}", expected: Enforcing},
		{name: "pr_comment expression cannot weaken", input: "pr_comment: ${{ inputs.pr_comment }}", expected: Enforcing},
		{name: "format expression cannot weaken", input: "format: ${{ inputs.format }}", expected: Enforcing},
		{name: "push expression cannot weaken", input: "push: ${{ inputs.push }}", expected: Enforcing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// lint: false disables the sibling buf lint check so this
			// suite grades buf breaking behavior strictly in isolation.
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", bufActionWorkflow("lint: false", tc.input))
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

// runStep renders run as a `- run: |` block, indenting every continuation
// line to keep it inside the YAML block scalar.
func runStep(run string) string {
	return "      - run: |\n          " + strings.ReplaceAll(run, "\n", "\n          ") + "\n"
}

// buf breaking fails the step on every breaking change and has no flag that
// turns that off, so a CLI run gates the merge; || true alone weakens it.
func TestBufBreakingCLIGradesCorrectly(t *testing.T) {
	for _, tt := range []struct {
		name, run string
		want      Verdict
	}{
		{"bare", "buf breaking", Enforcing},
		{"against flag", "buf breaking --against .git#refs/heads/main", Enforcing},
		{"target and error format", "buf breaking --error-format github-actions ./proto", Enforcing},
		{"continuation", "buf breaking \\\n  --against .git#refs/heads/main", Enforcing},
		{"docker image", "docker run --rm -v $PWD:/input bufbuild/buf breaking /input", Enforcing},
		{"versioned docker tag", "docker run bufbuild/buf:v1.32.0 breaking --against main", Enforcing},
		{"go run", "go run github.com/bufbuild/buf/cmd/buf@v1.32.0 breaking --against main", Enforcing},
		{"npx", "npx @bufbuild/buf@1.32.0 breaking", Enforcing},
		{"swallowed", "buf breaking --against main || true", Advisory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assessments := gradeFileAssessments(t, parser.NewGithubParser(), ".github/workflows/buf.yml", `
on: pull_request
jobs:
  breaking:
    steps:
`+runStep(tt.run))
			tools := assessments["Linter"].Tools
			require.Len(t, tools, 1)
			assert.Equal(t, "buf breaking", tools[0].Name)
			assert.Equal(t, tt.want, assessments["Linter"].Verdict)
		})
	}
}

// The report lists "buf breaking" as its own tool next to buf lint, each with
// its own verdict.
func TestBufBreakingIsItsOwnTool(t *testing.T) {
	for _, tt := range []struct {
		name, run string
		want      []Tool
	}{
		{"breaking run", "buf breaking --against main", []Tool{{Name: "buf breaking", Verdict: Enforcing}}},
		{"lint run", "buf lint", []Tool{{Name: "buf lint", Verdict: Enforcing}}},
		{"both runs", "buf breaking --against main\nbuf lint", []Tool{
			{Name: "buf breaking", Verdict: Enforcing}, {Name: "buf lint", Verdict: Enforcing},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assessments := gradeFileAssessments(t, parser.NewGithubParser(), ".github/workflows/buf.yml", `
on: pull_request
jobs:
  buf:
    steps:
`+runStep(tt.run))
			tools := assessments["Linter"].Tools
			require.Len(t, tools, len(tt.want))
			for i, want := range tt.want {
				assert.Equal(t, want.Name, tools[i].Name)
				assert.Equal(t, want.Verdict, tools[i].Verdict)
			}
		})
	}
}

// One buf-action step runs both checks; the report lists each tool with its
// own verdict, so lint off does not weaken breaking.
func TestBufActionReportsBothTools(t *testing.T) {
	assessments := gradeFileAssessments(t, parser.NewGithubParser(), ".github/workflows/buf.yml", `
on: pull_request
jobs:
  buf:
    steps:
      - uses: bufbuild/buf-action@v1
        with:
          lint: false
`)
	assert.Equal(t, Enforcing, assessments["Linter"].Verdict)
	tools := assessments["Linter"].Tools
	require.Len(t, tools, 2)
	for i, want := range []Tool{{Name: "buf breaking", Verdict: Enforcing}, {Name: "buf lint", Verdict: Advisory}} {
		assert.Equal(t, want.Name, tools[i].Name)
		assert.Equal(t, want.Verdict, tools[i].Verdict)
	}
}

// Names, passive commands and unexpanded targets never run buf breaking, and
// two commands on separate lines cannot combine into one.
func TestBufBreakingNonInvocationsDoNotCoverLinter(t *testing.T) {
	for _, tt := range []struct {
		name, workflowName, job, run string
	}{
		{"workflow name prose", "Protobuf breaking change detection", "checks", "echo done"},
		{"workflow named buf breaking", "buf breaking", "checks", "echo done"},
		{"job name", "CI", "protobuf-breaking", "echo done"},
		{"passive echo", "CI", "checks", `echo "buf breaking: clean against main."`},
		{"make target", "CI", "checks", "make buf-breaking"},
		{"version check", "CI", "checks", "buf --version"},
		{"install", "CI", "checks", "go install github.com/bufbuild/buf/cmd/buf@latest"},
		{"file arguments", "CI", "checks", "git diff buf breaking.txt"},
		{"unrelated commands across lines", "CI", "checks", "docker push registry.dev/buf\nbreaking check"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
name: `+tt.workflowName+`
on: pull_request
jobs:
  `+tt.job+`:
    steps:
`+runStep(tt.run))
			assert.NotContains(t, verdicts, "Linter")
		})
	}
}

// lychee-action fails the build on a broken link unless fail is false.
func TestLycheeActionFailInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default fail is enforcing", expected: Enforcing},
		{name: "fail disabled is advisory", input: "fail: false", expected: Advisory},
		{name: "expression is unknown", input: "fail: ${{ inputs.fail }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  links:
    steps:
      - uses: lycheeverse/lychee-action@v2
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

// json-yaml-validate fails the build on an invalid file unless mode is warn.
func TestJsonYamlValidateModeInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default is enforcing", expected: Enforcing},
		{name: "mode warn is advisory", input: "mode: warn", expected: Advisory},
		{name: "mode fail is enforcing", input: "mode: fail", expected: Enforcing},
		{name: "expression is unknown", input: "mode: ${{ inputs.mode }}", expected: Unknown},
		{name: "comment is enforcing", input: `comment: "true"`, expected: Enforcing},
		{name: "use_gitignore false is enforcing", input: "use_gitignore: false", expected: Enforcing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  validate:
    steps:
      - uses: GrantBirki/json-yaml-validate@v5
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

// Harden-Runner watches the runner for the rest of the job it is in;
// egress-policy audit only records what happened, block (the default) refuses
// the calls that are not allowed.
func TestHardenRunnerEgressPolicyGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default egress-policy is block", expected: Enforcing},
		{name: "allowed-endpoints without egress-policy is enforcing", input: "allowed-endpoints: github.com:443", expected: Enforcing},
		{name: "egress-policy block is enforcing", input: "egress-policy: block", expected: Enforcing},
		{name: "egress-policy audit only records", input: "egress-policy: audit", expected: Advisory},
		{name: "expression is unknown", input: "egress-policy: ${{ inputs.policy }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  build:
    steps:
      - uses: step-security/harden-runner@v2
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Workflow Security"])
		})
	}
}

// Cimon watches the runner at runtime; prevent defaults to false, which
// only detects, and prevent: true blocks calls outside the allow list.
func TestCimonPreventGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
		repair   string
	}{
		{name: "default prevent is false", expected: Advisory, repair: "set `prevent: true` on the step"},
		{name: "prevent true is enforcing", input: "prevent: true", expected: Enforcing},
		{name: "prevent false is advisory", input: "prevent: false", expected: Advisory, repair: "set `prevent: true` on the step"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  build:
    steps:
      - uses: cycodelabs/cimon-action@v0
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			assessment := gradeFileAssessments(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)["Workflow Security"]
			assert.Equal(t, tc.expected, assessment.Verdict)
			assert.Equal(t, tc.repair, assessment.Repair)
		})
	}
}

// Cypress's action installs dependencies and runs the tests; with runTests
// off it only installs, builds and starts servers.
func TestCypressRunTestsInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default runs the tests", expected: Enforcing},
		{name: "runTests false only installs", input: "runTests: false", expected: Advisory},
		{name: "runTests 0 only installs", input: "runTests: 0", expected: Advisory},
		{name: "expression is unknown", input: "runTests: ${{ inputs.run }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  e2e:
    steps:
      - uses: cypress-io/github-action@v6
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/e2e.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Unit Tests"])
		})
	}
}

func TestCodespellActionOnlyWarnInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default is enforcing", expected: Enforcing},
		{name: "only_warn 1 is advisory", input: "only_warn: 1", expected: Advisory},
		{name: "only_warn true is advisory", input: "only_warn: true", expected: Advisory},
		{name: "expression is unknown", input: "only_warn: ${{ inputs.only_warn }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  spelling:
    steps:
      - uses: codespell-project/actions-codespell@v2
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

func TestSkyWalkingEyesModesGradeCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"license-eye header check":                                             Enforcing,
		"license-eye -c .licenserc.yaml dependency check":                      Enforcing,
		"license-eye header fix":                                               Advisory,
		"license-eye dependency resolve --summary ./dist-material/LICENSE.tpl": Partial,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  license:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["License Compliance"], run)
	}
}

func TestSkyWalkingEyesActionModeInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		uses     string
		input    string
		expected Verdict
	}{
		{name: "header default is enforcing", uses: "apache/skywalking-eyes/header@v0.9.0", expected: Enforcing},
		{name: "header mode fix is advisory", uses: "apache/skywalking-eyes/header@v0.9.0", input: "mode: fix", expected: Advisory},
		{name: "header mode expression is unknown", uses: "apache/skywalking-eyes/header@v0.9.0", input: "mode: ${{ env.LICENCE_MODE }}", expected: Unknown},
		{name: "dependency default is enforcing", uses: "apache/skywalking-eyes/dependency@v0.9.0", expected: Enforcing},
		{name: "dependency mode resolve is partial", uses: "apache/skywalking-eyes/dependency@v0.9.0", input: "mode: resolve", expected: Partial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  license:
    steps:
      - uses: ` + tc.uses + `
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["License Compliance"])
		})
	}
}

func TestCSpellNoExitCodeGradesAdvisory(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"npx cspell lint .":                Enforcing,
		"npx cspell lint --no-exit-code .": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  spelling:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestCSpellActionStrictInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default is enforcing", expected: Enforcing},
		{name: "strict false is advisory", input: "strict: false", expected: Advisory},
		{name: "expression is unknown", input: "strict: ${{ inputs.strict }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  spelling:
    steps:
      - uses: streetsidesoftware/cspell-action@v9
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

func TestCheckSpellingActionInputsGradeCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default is enforcing", expected: Enforcing},
		{name: "quit_without_error 1 is advisory", input: "quit_without_error: 1", expected: Advisory},
		{name: "quit_without_error true is advisory", input: "quit_without_error: true", expected: Advisory},
		{name: "quit_without_error 0 is enforcing", input: "quit_without_error: 0", expected: Enforcing},
		{name: "use_sarif 1 is advisory", input: "use_sarif: 1", expected: Advisory},
		{name: "use_sarif true is advisory", input: "use_sarif: true", expected: Advisory},
		{name: "task comment is advisory", input: "task: comment", expected: Advisory},
		{name: "task collapse_previous_comment is advisory", input: "task: collapse_previous_comment", expected: Advisory},
		{name: "followup expression is unknown", input: "task: ${{ needs.spelling.outputs.followup }}", expected: Unknown},
		{name: "suppress_push_for_open_pull_request stays enforcing", input: "suppress_push_for_open_pull_request: 1", expected: Enforcing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  spelling:
    steps:
      - uses: check-spelling/check-spelling@v0.0.26
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

// github-action-benchmark only comments on a regression unless fail-on-alert
// is true, and its former name rhysd/ is still in older workflows.
func TestGithubActionBenchmarkFailOnAlertGradesAdvisory(t *testing.T) {
	for _, tc := range []struct {
		name     string
		uses     string
		input    string
		expected Verdict
	}{
		{name: "fail-on-alert true is a gate", uses: "benchmark-action/github-action-benchmark@v1", input: "fail-on-alert: true", expected: Enforcing},
		{name: "fail-on-alert default is advisory", uses: "benchmark-action/github-action-benchmark@v1", expected: Advisory},
		{name: "fail-on-alert false is advisory", uses: "benchmark-action/github-action-benchmark@v1", input: "fail-on-alert: false", expected: Advisory},
		{name: "former name with true is a gate", uses: "rhysd/github-action-benchmark@v1", input: "fail-on-alert: TRUE", expected: Enforcing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  bench:
    steps:
      - uses: ` + tc.uses + `
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Performance Testing"])
		})
	}
}

// compressed-size-action has no fail input, so it only reports sizes and is
// always advisory, whatever its inputs say.
func TestCompressedSizeActionGradesAdvisory(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
	}{
		{name: "no inputs"},
		{name: "repo-token", input: "repo-token: ${{ secrets.GITHUB_TOKEN }}"},
		{name: "use-check", input: "use-check: true"},
		{name: "minimum-change-threshold", input: "minimum-change-threshold: 1000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  size:
    steps:
      - uses: preactjs/compressed-size-action@v2
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, Advisory, verdicts["Performance Testing"])
		})
	}
}

// Size Limit fails on an exceeded limit unless --why, which exits 0.
func TestSizeLimitWhyGradesAdvisory(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"npx size-limit":       Enforcing,
		"npx size-limit --why": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  size:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Performance Testing"], run)
	}
}

// Lighthouse CI fails only on an assertion: assert and --assert.* flags can,
// a bare autorun or a --config file may, and collect-and-upload never does.
func TestLighthouseCIExitsZeroUnlessAsserts(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"npx lhci autorun --upload.target=temporary-public-storage":                                        Advisory,
		"npx lhci autorun --upload.target=temporary-public-storage --assert.preset=lighthouse:recommended": Enforcing,
		"npx lhci assert":                                       Enforcing,
		"pnpm dlx @lhci/cli@0.13.x assert":                      Enforcing,
		"lhci autorun --config=./lighthouserc.json":             Unknown,
		"lhci autorun":                                          Unknown,
		"lhci autorun --collect.url http://localhost:3000":      Unknown,
		"lhci autorun --collect.startServerCommand 'npm start'": Unknown,
		`lhci autorun --collect.startServerCommand="npm run serve" --collect.url=http://localhost:3000`:  Unknown,
		"lhci autorun --collect.startServerCommand 'npm start' --upload.target=temporary-public-storage": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  perf:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Performance Testing"], run)
	}
}

// treosh/lighthouse-ci-action asserts only when budgetPath is set.
func TestLighthouseCIActionBudgetPathGradesAdvisory(t *testing.T) {
	for _, tc := range []struct {
		name     string
		budget   string
		expected Verdict
	}{
		{name: "no budgetPath is advisory", expected: Advisory},
		{name: "budgetPath file is a gate", budget: "budgetPath: ./budget.json", expected: Enforcing},
		{name: "budgetPath expression is unknown", budget: "budgetPath: ${{ inputs.budget }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  perf:
    steps:
      - uses: treosh/lighthouse-ci-action@v12
        with:
          urls: https://example.com
`
			if tc.budget != "" {
				workflow += "          " + tc.budget + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Performance Testing"])
		})
	}
}

// Both size-limit actions fail the job when a limit is exceeded.
func TestSizeLimitActionsGradeEnforcing(t *testing.T) {
	for _, uses := range []string{"andresz1/size-limit-action@v1", "ant-design/size-limit-action@master"} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  size:
    steps:
      - uses: `+uses+`
        with:
          github_token: ${{ secrets.GITHUB_TOKEN }}
`)
		assert.Equal(t, Enforcing, verdicts["Performance Testing"], uses)
	}
}

// bundlewatch fails the job when a file is too big; update-max-sizes checks nothing.
func TestBundlewatchGrades(t *testing.T) {
	for step, expected := range map[string]Verdict{
		"run: npx bundlewatch --config .bundlewatch.config.json": Enforcing,
		"run: npx bundlewatch --no-compare":                      Enforcing,
		"uses: jackyef/bundlewatch-gh-action@0.3.0":              Enforcing,
		"run: npx bundlewatch || true":                           Advisory,
		"run: npx bundlewatch update-max-sizes --write":          Verdict(""),
	} {
		t.Run(step, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  size:
    steps:
      - `+step+`
`)
			assert.Equal(t, expected, verdicts["Performance Testing"])
		})
	}
}

// Each of these tools reports and exits 0 in some form, or stops failing on
// part of what it finds.
func TestToolFormsThatCannotFail(t *testing.T) {
	step := func(lines ...string) string {
		return "    runs-on: ubuntu-latest\n    steps:\n      - " + strings.Join(lines, "\n        ") + "\n"
	}
	osv := "    uses: google/osv-scanner-action/.github/workflows/osv-scanner-reusable.yml@v2.3.0\n"
	// A setup step does not break the build, but a following real run does.
	setupThenBreaking := step("uses: bufbuild/buf-action@v1", "with:", "  setup_only: true") +
		"      - run: buf breaking --against main\n"
	bufBreakingAction := step("uses: bufbuild/buf-breaking-action@v1", "with:", "  against: .git#refs/heads/main")
	for _, tt := range []struct {
		name, category, job string
		want                Verdict
	}{
		{"zizmor action default", "Workflow Security", step("uses: zizmorcore/zizmor-action@v0.8.1"), Advisory},
		{"zizmor action advanced security", "Workflow Security", step("uses: zizmorcore/zizmor-action@v0.8.1", "with:", "  advanced-security: true"), Advisory},
		{"zizmor action fails", "Workflow Security", step("uses: zizmorcore/zizmor-action@v0.8.1", "with:", "  advanced-security: 'false'"), Enforcing},
		{"zizmor action expression", "Workflow Security", step("uses: zizmorcore/zizmor-action@v0.8.1", "with:", "  advanced-security: ${{ inputs.sarif }}"), Unknown},
		{"zizmor sarif", "Workflow Security", step("run: uvx zizmor --format=sarif . > results.sarif"), Advisory},
		{"zizmor no exit codes", "Workflow Security", step("run: zizmor --no-exit-codes .github/workflows"), Advisory},
		{"zizmor", "Workflow Security", step("run: zizmor --format github --min-severity high ."), Enforcing},
		{"buf setup only", "Linter", step("uses: bufbuild/buf-action@v1", "with:", "  setup_only: true"), Advisory},
		{"buf action", "Linter", step("uses: bufbuild/buf-action@v1"), Enforcing},
		{"buf breaking action", "Linter", bufBreakingAction, Enforcing},
		{"buf setup then breaking run", "Linter", setupThenBreaking, Enforcing},
		{"swiftlint fix", "Linter", step("run: docker run --rm -v $PWD:/work ghcr.io/realm/swiftlint:latest --fix"), Advisory},
		{"swiftlint lenient", "Linter", step("run: swiftlint lint --lenient"), Advisory},
		{"swiftlint strict", "Linter", step("run: swiftlint lint --strict"), Enforcing},
		{"flutter no fatal infos", "Linter", step("run: flutter analyze --no-fatal-infos"), Partial},
		{"dart no fatal warnings", "Linter", step("run: dart analyze --no-fatal-warnings lib"), Partial},
		{"dart fatal infos", "Linter", step("run: dart analyze --fatal-infos"), Enforcing},
		{"knip", "Linter", step("run: npx knip"), Enforcing},
		{"knip zero budget", "Linter", step("run: knip --max-issues 0"), Enforcing},
		{"knip no exit code", "Linter", step("run: pnpm knip --no-exit-code"), Advisory},
		{"knip budget", "Linter", step("run: knip --max-issues 50"), Partial},
		{"knip budget equals", "Linter", step("run: knip --max-issues=50"), Partial},
		{"knip fix", "Linter", step("run: pnpm knip --fix"), Partial},
		{"knip fix type", "Linter", step("run: knip --fix-type exports,types"), Partial},
		{"knip format flag", "Linter", step("run: knip -F"), Enforcing},
		{"knip reporter", "Linter", step("run: knip --reporter json > knip.json"), Enforcing},
		{"pre-commit staged files", "Linter", step("run: pre-commit run --show-diff-on-failure"), Advisory},
		{"pre-commit one hook", "Linter", step("uses: pre-commit/action@v3.0.1", "with:", "  extra_args: trailing-whitespace"), Advisory},
		{"pre-commit arguments", "Linter", step("run: pre-commit run $PRE_COMMIT_ARGS"), Unknown},
		{"pre-commit all files", "Linter", step("run: uv run pre-commit run -a"), Enforcing},
		{"pre-commit refs", "Linter", step("run: pre-commit run --from-ref origin/main --to-ref HEAD"), Enforcing},
		{"pre-commit abbreviated all files", "Linter", step("run: pre-commit run --all --show-diff-on-failure"), Enforcing},
		{"pre-commit shortest abbreviation", "Linter", step("run: pre-commit run --a"), Enforcing},
		{"pre-commit abbreviated in quotes", "Linter", step(`run: bash -c "pre-commit run --all"`), Enforcing},
		{"pre-commit abbreviated refs", "Linter", step("run: pre-commit run --fr origin/main --to HEAD"), Enforcing},
		{"pre-commit short flags together", "Linter", step("run: pre-commit run -av generate-actions-workflow"), Enforcing},
		{"pre-commit verbose then all", "Linter", step("run: pre-commit run -va"), Enforcing},
		{"pre-commit show diff abbreviated", "Linter", step("run: pre-commit run --show-diff -v"), Advisory},
		{"pre-commit config is not a selection", "Linter", step("run: pre-commit run -c .pre-commit-ci.yaml"), Advisory},
		{"pre-commit action", "Linter", step("uses: pre-commit/action@v3.0.1"), Enforcing},
		{"prek last commit", "Linter", step("run: prek run --last-commit"), Enforcing},
		{"osv no fail", "SCA", osv + "    with:\n      fail-on-vuln: false\n", Advisory},
		{"osv", "SCA", osv, Enforcing},
		{"govulncheck sarif", "SCA", step("run: go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 -format sarif ./... > gh.sarif"), Advisory},
		{"govulncheck json", "SCA", step("run: govulncheck -json ./..."), Advisory},
		{"govulncheck json off", "SCA", step("run: govulncheck -json=false ./..."), Enforcing},
		{"govulncheck text", "SCA", step("run: govulncheck -format text ./..."), Enforcing},
		{"govulncheck action sarif", "SCA", step("uses: golang/govulncheck-action@v1", "with:", "  output-format: sarif"), Advisory},
		{"govulncheck action", "SCA", step("uses: golang/govulncheck-action@v1"), Enforcing},
	} {
		t.Run(tt.name, func(t *testing.T) {
			workflow := "on: pull_request\njobs:\n  checks:\n" + tt.job
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/checks.yml", workflow)
			assert.Equal(t, tt.want, verdicts[tt.category])
		})
	}
	// The breaking action's finding names its own tool, not the lint sibling.
	tools := gradeFileAssessments(t, parser.NewGithubParser(), ".github/workflows/checks.yml",
		"on: pull_request\njobs:\n  checks:\n"+bufBreakingAction)["Linter"].Tools
	require.Len(t, tools, 1)
	assert.Equal(t, "buf breaking", tools[0].Name)
	assert.Equal(t, Enforcing, tools[0].Verdict)
}

// The psf/black action runs black --check --diff unless options replaces it.
func TestBlackActionGradesAsTheCommandItRuns(t *testing.T) {
	for _, tc := range []struct {
		name, with string
		want       Verdict
	}{
		{"default options", "", Enforcing},
		{"options with check", "        with:\n          options: --check --verbose\n", Enforcing},
		{"options without check", "        with:\n          options: --line-length 101\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml",
				"on: pull_request\njobs:\n  format:\n    runs-on: x\n    steps:\n      - uses: psf/black@stable\n"+tc.with)
			assert.Equal(t, tc.want, verdicts["Linter"])
		})
	}
}

// The checks cargo-deny-action is given decide which categories it covers.
func TestCargoDenyActionGradesTheChecksItRuns(t *testing.T) {
	for _, tc := range []struct {
		name, with    string
		licenses, sca Verdict
	}{
		{"default inputs", "", Enforcing, Enforcing},
		{"advisories", "        with:\n          command-arguments: advisories\n", "", Enforcing},
		{"licenses", "        with:\n          command-arguments: licenses\n", Enforcing, ""},
		{"advisories and bans", "        with:\n          command: check\n          command-arguments: advisories bans\n", "", Enforcing},
		{"checks in command", "        with:\n          command: check advisories\n", "", Enforcing},
		{"checks from an expression", "        with:\n          command: check ${{ matrix.checks }}\n", Enforcing, Enforcing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml",
				"on: pull_request\njobs:\n  deny:\n    runs-on: x\n    steps:\n      - uses: EmbarkStudios/cargo-deny-action@v2\n"+tc.with)
			assert.Equal(t, tc.licenses, verdicts["License Compliance"])
			assert.Equal(t, tc.sca, verdicts["SCA"])
		})
	}
}

// basedpyright and pyrefly check fail on errors with no flag to turn it off.
func TestBasedpyrightAndPyreflyGradesEnforcing(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"uv run --no-sync basedpyright":        Enforcing,
		"basedpyright --level error":           Enforcing,
		"pyrefly check --output-format=github": Enforcing,
		"uv run pyrefly check --summary=none":  Enforcing,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  typecheck:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestPyreflyActionGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name            string
		args, stepExtra string
		expected        Verdict
	}{
		{name: "no input is enforcing", expected: Enforcing},
		{name: "args --summarize-errors is still enforcing", args: "--summarize-errors", expected: Enforcing},
		{name: "continue-on-error is advisory", stepExtra: "continue-on-error: true", expected: Advisory},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  typecheck:
    steps:
      - uses: facebook/pyrefly@main
`
			if tc.stepExtra != "" {
				workflow += "        " + tc.stepExtra + "\n"
			}
			if tc.args != "" {
				workflow += "        with:\n          args: " + tc.args + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

// ty exits 1 on error-level diagnostics unless --exit-zero says otherwise;
// --exit-zero-on-warning still fails on errors.
func TestTyExitZeroGradesAdvisory(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"uv run ty check":                 Enforcing,
		"uv run ty check --exit-zero":     Advisory,
		"ty check --exit-zero-on-warning": Enforcing,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  typecheck:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// Dialyzer fails on warnings by default; --ignore-exit-status and || true
// keep it at exit 0, and building the PLT analyses nothing.
func TestDialyzerGradesCorrectly(t *testing.T) {
	grade := func(run string) map[string]Verdict {
		return gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  static:
    steps:
      - run: `+run+`
`)
	}
	for run, expected := range map[string]Verdict{
		"mix dialyzer":                      Enforcing,
		"mix dialyzer --format github":      Enforcing,
		"rebar3 dialyzer":                   Enforcing,
		"rebar3 as test dialyzer":           Enforcing,
		"mix do compile, dialyzer":          Enforcing,
		"mix dialyzer --ignore-exit-status": Advisory,
		"mix dialyzer || true":              Advisory,
	} {
		assert.Equal(t, expected, grade(run)["Linter"], run)
	}
	for _, run := range []string{"mix dialyzer --plt", "mix dialyzer.build"} {
		assert.NotContains(t, grade(run), "Linter", run)
	}
}

// Trivy and grype read their settings from the environment, which a
// workflow sets as often in env: as before the command.
func TestEnvSettingsAreRead(t *testing.T) {
	for _, tc := range []struct {
		name, workflowEnv, jobEnv, stepEnv, run, category string
		expected                                          Verdict
	}{
		{name: "step env fails", stepEnv: "TRIVY_EXIT_CODE: 1", run: "trivy fs .", category: "SCA", expected: Enforcing},
		{name: "job env fails", jobEnv: "TRIVY_EXIT_CODE: '1'", run: "trivy fs .", category: "SCA", expected: Enforcing},
		{name: "workflow env fails", workflowEnv: "TRIVY_EXIT_CODE: 1", run: "trivy fs .", category: "SCA", expected: Enforcing},
		{name: "step env outranks job env", jobEnv: "TRIVY_EXIT_CODE: 1", stepEnv: "TRIVY_EXIT_CODE: 0", run: "trivy fs .", category: "SCA", expected: Advisory},
		{name: "env zero", stepEnv: "TRIVY_EXIT_CODE: 0", run: "trivy fs .", category: "SCA", expected: Advisory},
		{name: "env expression", stepEnv: "TRIVY_EXIT_CODE: ${{ inputs.exit-code }}", run: "trivy fs .", category: "SCA", expected: Unknown},
		{name: "env config", stepEnv: "TRIVY_CONFIG: ci/trivy.yaml", run: "trivy fs .", category: "SCA", expected: Unknown},
		{name: "grype severity", stepEnv: "GRYPE_FAIL_ON_SEVERITY: high", run: "grype dir:.", category: "SCA", expected: Enforcing},
		{name: "unread variables", stepEnv: "GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}\n          CONFIG: ${{ inputs.config }}", run: "trivy fs .", category: "SCA", expected: Advisory},
		{name: "unread dollar", jobEnv: "PATH_EXTRA: $HOME/bin", run: "pre-commit run --all-files", category: "Linter", expected: Enforcing},
		{name: "env set by expression", jobEnv: "${{ fromJSON(inputs.env) }}", run: "trivy fs --exit-code 1 .", category: "SCA", expected: Enforcing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			block := func(indent, env string) string {
				if env == "" {
					return ""
				}
				if strings.HasPrefix(env, "${{") {
					return indent + "env: " + env + "\n"
				}
				return indent + "env:\n" + indent + "  " + env + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", "on: pull_request\n"+
				block("", tc.workflowEnv)+"jobs:\n  scan:\n"+block("    ", tc.jobEnv)+
				"    steps:\n      - run: "+tc.run+"\n"+block("        ", tc.stepEnv))
			assert.Equal(t, tc.expected, verdicts[tc.category])
		})
	}
}

// Invoke-Pester reports failures and sets $LASTEXITCODE without exiting. Only
// -CI and -EnableExit make the call itself exit non-zero; -CI:$false turns
// -CI off, and any other invocation leaves the outcome to what runs around
// it, which the workflow text alone cannot say.
func TestPesterExitFlagsGradeCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"Invoke-Pester -Path tests -CI":                   Enforcing,
		"Invoke-Pester -Script ./tests -EnableExit":       Enforcing,
		"pwsh -Command \"Invoke-Pester -Path tests -CI\"": Enforcing,
		"pwsh -c 'Invoke-Pester -CI'":                     Enforcing,
		"Invoke-Pester -Path tests -Output Detailed":      Unknown,
		"Invoke-Pester -Configuration $config":            Unknown,
		"Invoke-Pester -Path tests -CI:$false":            Unknown,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  pwsh:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

func TestPSScriptAnalyzerExitFlagsGradeCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"Invoke-ScriptAnalyzer -Path . -Recurse -Severity Error -EnableExit": Enforcing,
		"Invoke-ScriptAnalyzer -Path . -EnableExit:$true":                    Enforcing,
		`pwsh -Command "Invoke-ScriptAnalyzer -Path . -EnableExit"`:          Enforcing,
		"Invoke-ScriptAnalyzer -Path . -Recurse":                             Advisory,
		"Invoke-ScriptAnalyzer -Path . -EnableExit:$false":                   Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  pwsh:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}

	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  pwsh:
    steps:
      - run: |
          $results = Invoke-ScriptAnalyzer -Path . -Recurse
          if ($results) { exit 1 }
`)
	assert.Equal(t, Unknown, verdicts["Linter"])
}

func TestPSScriptAnalyzerActionEnableExitGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "no input is advisory", expected: Advisory},
		{name: "enableExit true is enforcing", input: "enableExit: true", expected: Enforcing},
		{name: "enableExit false is enforcing", input: "enableExit: false", expected: Enforcing},
		{name: "expression is unknown", input: "enableExit: ${{ inputs.strict }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  pwsh:
    steps:
      - uses: microsoft/psscriptanalyzer-action@v1.1
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

func TestJuliaTestsAndCoverageGradeCorrectly(t *testing.T) {
	for name, tc := range map[string]struct {
		step     string
		category string
		expected Verdict
	}{
		"runtest action":                {step: "uses: julia-actions/julia-runtest@v1", category: "Unit Tests", expected: Enforcing},
		"runtest action coverage false": {step: "uses: julia-actions/julia-runtest@v1\n        with:\n          coverage: false", category: "Unit Tests", expected: Enforcing},
		"Pkg.test in -e":                {step: "run: julia --project -e 'using Pkg; Pkg.test()'", category: "Unit Tests", expected: Enforcing},
		"runtests.jl script":            {step: "run: julia --project=. test/runtests.jl", category: "Unit Tests", expected: Enforcing},
		"shell julia step":              {step: "shell: julia --color=yes {0}\n        run: |\n          using Pkg\n          Pkg.test(coverage=true)", category: "Unit Tests", expected: Enforcing},
		"Pkg.test swallowed":            {step: "run: julia --project -e 'using Pkg; Pkg.test()' || true", category: "Unit Tests", expected: Advisory},
		"Pkg.instantiate only":          {step: "run: julia --project -e 'using Pkg; Pkg.instantiate()'", category: "Unit Tests", expected: ""},
		"processcoverage alone":         {step: "uses: julia-actions/julia-processcoverage@v1", category: "Coverage", expected: Enforcing},
		"Coverage.jl Codecov submit":    {step: "run: julia -e 'using Coverage; Codecov.submit(process_folder())'", category: "Coverage", expected: Enforcing},
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  julia:
    steps:
      - `+tc.step+`
`)
		assert.Equal(t, tc.expected, verdicts[tc.category], name)
	}
}

// JuliaFormatter fails only with a gate of its own: jlfmt --check, or an
// exit/error/throw/@assert in the script. format() and --inplace alone leave
// it to a later git diff step (#678).
func TestJuliaFormatterGradesCorrectly(t *testing.T) {
	for step, expected := range map[string]Verdict{
		"run: jlfmt --check --verbose .":                               Enforcing,
		"run: jlfmt -c src/":                                           Enforcing,
		"run: julia -m JuliaFormatter --check .":                       Enforcing,
		`run: julia -e 'using JuliaFormatter; format(".") || exit(1)'`: Enforcing,
		`run: julia -e 'using JuliaFormatter; format(".", overwrite=false) || error("not formatted")'`: Enforcing,
		"run: |\n          julia -e 'using JuliaFormatter; exit(format(\".\") ? 0 : 1)'":               Enforcing,
		`run: julia -e 'using JuliaFormatter; @assert format(".")'`:                                    Enforcing,
		`run: julia -e 'using JuliaFormatter; format(".", verbose=true)'`:                              Unknown,
		"run: $HOME/.julia/bin/jlfmt --inplace -v .":                                                   Unknown,
		`run: julia -e 'using JuliaFormatter; format(".") || @error("not formatted")'`:                 Unknown,
		`run: julia -e 'using JuliaFormatter; format(".") || exit(0)'`:                                 Unknown,
		"run: jlfmt src/Foo.jl":                                Advisory,
		"run: jlfmt --diff src/Foo.jl":                         Advisory,
		"run: jlfmt --check . || true":                         Advisory,
		"run: jlfmt --jlfmt-path=/opt/jlfmt src/a.jl":          "",
		`run: julia -e 'using Pkg; Pkg.add("JuliaFormatter")'`: "",
		"shell: julia --color=yes {0}\n        run: |\n          using JuliaFormatter\n          format(\".\"; verbose=true) || exit(1)": Enforcing,
		"uses: julia-actions/julia-format@v4": Enforcing,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - `+step+`
`)
		assert.Equal(t, expected, verdicts["Linter"], step)
	}
}

func TestCoverageCommentActionsGradeEnforcing(t *testing.T) {
	for _, action := range []string{
		"py-cov-action/python-coverage-comment-action",
		"ewjoachim/python-coverage-comment-action",
		"MishaKav/pytest-coverage-comment",
		"davelosert/vitest-coverage-report-action",
		"romeovs/lcov-reporter-action",
		"zgosalvez/github-actions-report-lcov",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  coverage:
    steps:
      - uses: `+action+`@v1
`)
		assert.Equal(t, Enforcing, verdicts["Coverage"], action)
	}
}

func TestSbtMillScalaCliGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"sbt +test":                     Enforcing,
		`sbt -v "testOnly foo.BarSpec"`: Enforcing,
		"./mill __.test":                Enforcing,
		`./mill -ij1 "__.test"`:         Enforcing,
		"scala-cli test .":              Enforcing,
		"sbt test || true":              Advisory,
		"sbt Test/compile":              "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  build:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

func TestZigTestGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"zig build test": Enforcing,
		"nix develop -c zig build -Dapp-runtime=none test": Enforcing,
		"zig test src/main.zig":                            Enforcing,
		"zig build":                                        "",
		"zig fmt --check .":                                "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  build:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

// cabal, stack, dune, gleam, busted and luarocks exit non-zero when a test
// fails. The --dry-run, --no-run-tests, --list and --prepare forms only plan,
// build or list (#815).
func TestHaskellOcamlGleamLuaTestGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"cabal test all": Enforcing,
		"$CABAL v2-test $ARG_COMPILER $ARG_TESTS $ARG_BENCH all --test-show-details=direct": Enforcing,
		"stack test --system-ghc":           Enforcing,
		"stack build --test":                Enforcing,
		"opam exec -- dune runtest":         Enforcing,
		"dune build @runtest":               Enforcing,
		"gleam test --target erlang":        Enforcing,
		"busted -o utfTerminal":             Enforcing,
		"luarocks test --local":             Enforcing,
		"cabal test all || true":            Advisory,
		"stack build --test --no-run-tests": "",
		"stack test --only-dependencies":    "",
		"cabal build all":                   "",
		"dune build @fmt":                   "",
		"busted --list":                     "",
		"luarocks test --prepare":           "",
		"luarocks install busted":           "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  build:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

// nox and hatch test run Python tests and exit non-zero when a test
// fails; nox counts a named session only when its name says tests, and
// its --list forms and hatch test --show run nothing (#816).
func TestNoxHatchTestGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"nox":                             Enforcing,
		"uvx nox -s tests -p 3.12":        Enforcing,
		"pipx run nox -s lint tests":      Enforcing,
		"hatch test --cover":              Enforcing,
		"hatch test -v -- -s":             Enforcing,
		"nox -s tests || true":            Advisory,
		"hatch test || true":              Advisory,
		"nox -s lint":                     "",
		"uvx nox -s docs":                 "",
		"nox -s tests --list":             "",
		"hatch test --show --python 3.12": "",
		"hatch run test:cov":              "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  build:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

func TestRakeRailsTestGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"bundle exec rake test":                      Enforcing,
		"bundle exec rake compile test":              Enforcing,
		"bin/rails test:all":                         Enforcing,
		"bin/rails db:test:prepare test test:system": Enforcing,
		"bundle exec rake test || true":              Advisory,
		"bin/rails db:test:prepare":                  "",
		"bin/rails test:prepare":                     "",
		"bundle exec rake":                           "",
		"bundle exec rake spec":                      "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  build:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

// bazel test and bazel coverage exit non-zero when a test fails; --keep_going
// doesn't change that. --nobuild stops before any test runs (#786).
func TestBazelTestGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"bazel test //...":                            Enforcing,
		"bazelisk test --config=ci ...":               Enforcing,
		"bazel test --keep_going //...":               Enforcing,
		"bazel coverage --combined_report=lcov //...": Enforcing,
		"bazel test //... || true":                    Advisory,
		"bazel build //...":                           "",
		"bazel test --nobuild //...":                  "",
		"bazel run //:buildifier.check":               "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  build:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

func TestProveGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"prove -l -r t": Enforcing,
		"sudo PATH=/usr/local/nginx/sbin:$PATH prove -r t": Enforcing,
		`LD_LIBRARY_PATH="$NGX_MODULE_PATH" prove -r t`:    Enforcing,
		"prove -l t || true":                               Advisory,
		"cpanm --installdeps .":                            "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  perl:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

// molecule test exits non-zero if any stage fails (#882); installing Molecule
// runs nothing.
func TestMoleculeTestGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"molecule test":            Enforcing,
		"molecule test -s default": Enforcing,
		"molecule test || true":    Advisory,
		"pip3 install ansible molecule molecule-plugins[docker] docker": "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  molecule:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

// behave and Cucumber exit non-zero when a scenario fails; --dry-run only
// parses the features (a wrapper's -d is not that), and installing either is
// not a run.
func TestBehaveAndCucumberGradeByExitCode(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"behave":                                    Enforcing,
		"python -m behave tests/e2e/features":       Enforcing,
		"bundle exec cucumber":                      Enforcing,
		"npx cucumber-js --tags 'not @broken'":      Enforcing,
		"xvfb-run -d npx cucumber-js":               Enforcing,
		"python -m behave -d features/":             "",
		"bundle exec cucumber || true":              Advisory,
		"bundle exec cucumber --dry-run --strict":   "",
		"pip install behave":                        "",
		"npm install --save-dev @cucumber/cucumber": "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  bdd:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

// typos exits 2 when it finds a typo; -w / --write-changes fixes every typo
// that has a single correction and only fails on the rest, so it is a fixer,
// not a check.
func TestTyposWriteChangesGradesAdvisory(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"typos":                               Enforcing,
		"typos --config=./.config/typos.toml": Enforcing,
		"typos -w":                            Advisory,
		"typos --write-changes":               Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  spelling:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// syncpack's checking sub-commands exit 1 on a problem; fix and fix-mismatches
// repair what they can and fail only on the rest; format without --check and
// update check nothing.
func TestSyncpackGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"syncpack lint":                      Enforcing,
		"npx -y syncpack@15.3.3 lint":        Enforcing,
		"syncpack list-mismatches":           Enforcing,
		"syncpack format --check":            Enforcing,
		"syncpack lint --dependencies fix":   Enforcing,
		"syncpack lint && syncpack fix":      Enforcing,
		"syncpack fix":                       Partial,
		"syncpack fix --dry-run":             Partial,
		"syncpack fix-mismatches":            Partial,
		"npx -y syncpack@15.3.3 fix":         Partial,
		"syncpack-fix-mismatches":            Partial,
		"syncpack lint || true":              Advisory,
		"syncpack format":                    "",
		"syncpack update":                    "",
		"syncpack format && syncpack update": "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  deps:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// yarn dedupe --check and pnpm dedupe --check exit non-zero when the lockfile
// has duplicates that could be merged; the plain commands rewrite the lockfile
// and check nothing.
func TestDedupeCheckGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"yarn dedupe --check":         Enforcing,
		"yarn dedupe -c":              Enforcing,
		"pnpm dedupe --check":         Enforcing,
		"yarn dedupe --check || true": Advisory,
		"yarn dedupe":                 "",
		"pnpm dedupe":                 "",
		"pnpm prune && pnpm dedupe":   "",
		"npm dedupe":                  "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lockfile:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// The crate-ci/typos action fails on typos unless write_changes fixes them
// away; a non-literal write_changes input cannot be graded.
func TestTyposActionWriteChangesInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default is enforcing", expected: Enforcing},
		{name: "write_changes true is advisory", input: "write_changes: true", expected: Advisory},
		{name: "expression is unknown", input: "write_changes: ${{ inputs.fix }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  spelling:
    steps:
      - uses: crate-ci/typos@v1
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

func TestTerraformValidateGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"terraform validate":                          Enforcing,
		"tofu validate -no-color":                     Enforcing,
		"terraform -chdir=examples/complete validate": Enforcing,
		"terraform validate || true":                  Advisory,
		"terraform init -backend=false":               "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  validate:
    steps:
      - run: `+run+`
`)
		if expected == "" {
			assert.NotContains(t, verdicts, "Linter", run)
			continue
		}
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
	for _, step := range []struct {
		body     string
		expected Verdict
	}{
		{"uses: dflook/terraform-validate@v3", Enforcing},
		{"uses: dflook/terraform-validate@v3\n        continue-on-error: true", Advisory},
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  validate:
    steps:
      - `+step.body+`
`)
		assert.Equal(t, step.expected, verdicts["Linter"], step.body)
	}
}

func TestPackerGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"packer validate .":                          Enforcing,
		"packer validate -syntax-only image.pkr.hcl": Enforcing,
		"packer fmt -check -recursive .":             Enforcing,
		"packer fmt --check image.pkr.hcl":           Enforcing,
		"packer validate . || true":                  Advisory,
		"packer fmt -check . || true":                Advisory,
		"packer init .":                              "",
		"packer build image.pkr.hcl":                 "",
		"packer fmt -diff -recursive .":              "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  packer:
    steps:
      - run: `+run+`
`)
		if expected == "" {
			assert.NotContains(t, verdicts, "Linter", run)
			continue
		}
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestScalafmtGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"sbt scalafmtCheckAll":                   Enforcing,
		"./bin/scalafmt --test":                  Enforcing,
		"./mill __.checkFormat":                  Enforcing,
		`./mill -j1 "_.jvm[_].__.checkFormat"`:   Enforcing,
		`sbt -v "+scalafmtCheckAll"`:             Enforcing,
		"scala-cli fmt . --check":                Enforcing,
		"sbt scalafmtCheckAll || true":           Advisory,
		"sbt scalafmtAll":                        "",
		"./mill mill.scalalib.scalafmt/reformat": "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// ormolu, fourmolu, elm-format, gleam format, ocamlformat and dune's @fmt
// alias fail only in their check forms; the rewriting forms say nothing.
func TestFunctionalFormattersGradeCorrectly(t *testing.T) {
	for step, expected := range map[string]Verdict{
		"run: ormolu --mode check src/Main.hs":   Enforcing,
		"run: fourmolu -m check src":             Enforcing,
		"run: npx elm-format --validate src":     Enforcing,
		"run: gleam format --check src test":     Enforcing,
		"run: ocamlformat --check bin/main.ml":   Enforcing,
		"run: opam exec -- dune build @fmt":      Enforcing,
		"run: dune fmt":                          Enforcing,
		"uses: ocaml/setup-ocaml/lint-fmt@v3":    Enforcing,
		"uses: haskell-actions/run-fourmolu@v11": Enforcing,
		"run: dune build @fmt || true":           Advisory,
		"run: fourmolu -i src":                   "",
		"run: ormolu --mode inplace src/Main.hs": "",
		"run: elm-format --yes src":              "",
		"run: gleam format src":                  "",
		"run: ocamlformat -i bin/main.ml":        "",
		"run: dune build @install":               "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - `+step+`
`)
		assert.Equal(t, expected, verdicts["Linter"], step)
	}
}

func TestScalafmtActionArgumentsInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default is enforcing", expected: Enforcing},
		{name: "list flag is enforcing", input: "arguments: '--list --mode diff-ref=origin/main'", expected: Enforcing},
		{name: "without check flag is advisory", input: "arguments: core pekko", expected: Advisory},
		{name: "expression is unknown", input: "arguments: ${{ inputs.args }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  format:
    steps:
      - uses: jrouly/scalafmt-native-action@v5
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

// ast-grep scan exits 1 when a rule at the error level matches; --update-all
// fixes the matches it can, and --warning/--info/--hint/--off lower every
// rule, so nothing can fail.
func TestAstGrepScanGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"ast-grep scan":                 Enforcing,
		"ast-grep scan --format github": Enforcing,
		"sg scan --json=compact":        Enforcing,
		"ast-grep scan --error":         Enforcing,
		"ast-grep scan --update-all":    Advisory,
		"ast-grep scan -U":              Advisory,
		"ast-grep scan --warning":       Advisory,
		"ast-grep scan --off":           Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  structure:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestAstGrepActionGradesEnforcing(t *testing.T) {
	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  structure:
    steps:
      - uses: ast-grep/action@v1.5.0
        with:
          version: 0.42.0
`)
	assert.Equal(t, Enforcing, verdicts["Linter"])
}

// ast-grep test checks the rules against their own examples and ast-grep run
// is a one-off search; neither checks the repository's code.
func TestAstGrepTestAndRunAreNotALinter(t *testing.T) {
	for _, run := range []string{"ast-grep test", "ast-grep run -p 'console.log($A)' src"} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  structure:
    steps:
      - run: `+run+`
`)
		assert.NotContains(t, verdicts, "Linter", run)
	}
}

func TestTerraformDocsExitsZeroUnlessOutputCheck(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"terraform-docs --output-check .":                             Enforcing,
		"terraform-docs -c .terraform-docs.yml --output-check=true .": Enforcing,
		"terraform-docs markdown table --output-file README.md .":     Advisory,
		"terraform-docs --output-check=false .":                       Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  docs:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestTaploCheckGradesEnforcing(t *testing.T) {
	for _, run := range []string{
		"taplo fmt --check --diff",
		`taplo lint --schema "file://${GITHUB_WORKSPACE}/schema.json" presets/*.toml`,
		"npx --yes @taplo/cli@0.7.0 fmt --check",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  toml:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, Enforcing, verdicts["Linter"], run)
	}
}

func TestTaploFmtWithoutCheckIsNotALinter(t *testing.T) {
	for _, run := range []string{"taplo fmt", "taplo fmt --diff"} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  toml:
    steps:
      - run: `+run+`
`)
		assert.NotContains(t, verdicts, "Linter", run)
	}
}

// composer validate exits 2 on a schema error or an out-of-date composer.lock,
// with or without --strict.
func TestComposerValidateGradesEnforcing(t *testing.T) {
	for _, run := range []string{"composer validate", "composer validate --strict"} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  composer:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, Enforcing, verdicts["Linter"], run)
	}
}

func TestComposerInstallIsNotALinter(t *testing.T) {
	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  composer:
    steps:
      - run: composer install
`)
	assert.NotContains(t, verdicts, "Linter")
}

// cppcheck exits 0 on findings unless --error-exitcode names a non-zero code.
func TestCppcheckErrorExitcodeControlsGating(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"cppcheck --enable=all --error-exitcode=1 src/":                     Enforcing,
		"cppcheck --project=build/compile_commands.json --error-exitcode=2": Enforcing,
		"cppcheck --error-exitcode=\"1\" src/":                              Enforcing,
		"cppcheck --enable=warning,style --inline-suppr src/":               Advisory,
		"cppcheck --error-exitcode=0 src/":                                  Advisory,
		"cppcheck --error-exitcode=$CPPCHECK_EXIT src/":                     Unknown,
		"cppcheck --error-exitcode=${{ inputs.exit-code }} src/":            Unknown,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// These print something and exit without checking any code.
func TestCppcheckWithoutAnalysisIsNotALinter(t *testing.T) {
	for _, run := range []string{
		"cppcheck --doc",
		"cppcheck --errorlist > errors.xml",
		"cppcheck --filesdir",
		"cppcheck-htmlreport --file=report.xml --report-dir=html",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.NotContains(t, verdicts, "Linter", run)
	}
}

// zig fmt --check prints the files that are not formatted and exits 1.
func TestZigFmtCheckGradesEnforcing(t *testing.T) {
	for _, run := range []string{
		"zig fmt --check .",
		"nix develop -c zig fmt --check .",
		"zig fmt --check --ast-check src",
		"zig fmt src build.zig --check",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, Enforcing, verdicts["Linter"], run)
	}
}

// Without --check, zig fmt rewrites the files and exits 0, and zig build fmt
// runs a step from build.zig that zanadir does not read.
func TestZigFmtWithoutCheckIsNotALinter(t *testing.T) {
	for _, run := range []string{"zig fmt .", "zig fmt --ast-check src", "zig build fmt"} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - run: `+run+`
`)
		assert.NotContains(t, verdicts, "Linter", run)
	}
}

// nixfmt and alejandra fail only with --check (-c), treefmt only with --ci or
// --fail-on-change, and statix only with its check sub-command.
func TestNixLintersGradeEnforcing(t *testing.T) {
	for _, run := range []string{
		"nixfmt --check flake.nix",
		"nix run nixpkgs#alejandra -- --check .",
		"nix shell nixpkgs#alejandra -c alejandra -c .",
		"nix run nixpkgs#nixfmt-tree -- --ci",
		"treefmt --fail-on-change",
		"statix check",
		"nix run nixpkgs#statix -- check .",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, Enforcing, verdicts["Linter"], run)
	}
}

// Without their check flags the Nix formatters rewrite the files and exit 0,
// and nix flake check and nix fmt run whatever flake.nix defines.
func TestNixFormattersWithoutCheckAreNotALinter(t *testing.T) {
	for _, run := range []string{
		"nixfmt flake.nix",
		"nix shell nixpkgs#alejandra -c alejandra .",
		"treefmt",
		"statix fix",
		"nix flake check",
		"nix fmt -- --ci",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - run: `+run+`
`)
		assert.NotContains(t, verdicts, "Linter", run)
	}
}

// deadnix exits 0 on findings unless --fail (-f) is given.
func TestDeadnixExitsZeroUnlessFail(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"deadnix --fail":                     Enforcing,
		"nix run nixpkgs#deadnix -- -f":      Enforcing,
		"nix develop .#ci --command deadnix": Advisory,
		"deadnix --edit":                     Advisory,
		"deadnix --fail || true":             Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// astro/deadnix-action passes its flags input, which defaults to --edit.
func TestDeadnixActionFlags(t *testing.T) {
	tests := []struct {
		name     string
		options  string
		expected Verdict
	}{
		{"no inputs", "", Advisory},
		{"fail", "        with:\n          flags: --fail\n", Enforcing},
		{"list only", "        with:\n          flags: \"-l\"\n", Advisory},
		{"expression", "        with:\n          flags: ${{ inputs.flags }}\n", Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - uses: astro/deadnix-action@main
`+tt.options)
			assert.Equal(t, tt.expected, verdicts["Linter"])
		})
	}
}

func TestTerraformDocsActionFailOnDiff(t *testing.T) {
	for _, tc := range []struct {
		name     string
		inputs   string
		expected Verdict
	}{
		{name: "no inputs is advisory", expected: Advisory},
		{name: "fail-on-diff true is enforcing", inputs: "          fail-on-diff: true\n", expected: Enforcing},
		{name: "fail-on-diff true with git-push true is advisory", inputs: "          fail-on-diff: true\n          git-push: true\n", expected: Advisory},
		{name: "expression input is unknown", inputs: "          fail-on-diff: ${{ inputs.check }}\n", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := "on: pull_request\njobs:\n  docs:\n    steps:\n      - uses: terraform-docs/gh-actions@v1.4.1\n"
			if tc.inputs != "" {
				workflow += "        with:\n" + tc.inputs
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

// Import Linter fails when a configured import contract is broken.
func TestImportLinterGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"lint-imports":                              Enforcing,
		"lint-imports --config pyproject.toml":      Enforcing,
		"uv run --directory api --dev lint-imports": Enforcing,
		"import-linter lint":                        Enforcing,
		"lint-imports || true":                      Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  imports:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// check-jsonschema validates JSON, YAML, and TOML schemas and exits 1 on failure.
func TestCheckJsonschemaGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"check-jsonschema --builtin-schema vendor.dependabot .github/dependabot.yml": Enforcing,
		"uvx check-jsonschema --schemafile schema.json data.json":                    Enforcing,
		"check-jsonschema --disable-formats '*' --schemafile schema.json data.json":  Enforcing,
		"check-github-workflows": Enforcing,
		"check-dependabot":       Enforcing,
		"check-jsonschema --builtin-schema vendor.dependabot .github/dependabot.yml || true": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// renovate-config-validator exits 1 on any error or warning whatever its flags,
// so the actions' strict input does not weaken it.
func TestRenovateConfigValidatorGradesCorrectly(t *testing.T) {
	for step, expected := range map[string]Verdict{
		"uses: suzuki-shunsuke/github-action-renovate-config-validator@v2.4.1":                                             Enforcing,
		"uses: suzuki-shunsuke/github-action-renovate-config-validator@v2.4.1\n        with:\n          strict: \"false\"": Enforcing,
		"uses: rinchsan/renovate-config-validator@v0.2.1":                                                                  Enforcing,
		"run: npx --yes --package renovate -- renovate-config-validator --strict":                                          Enforcing,
		"run: npx --yes --package renovate renovate-config-validator --strict --no-global .github/renovate.json5":          Enforcing,
		"run: npx --yes --package renovate -- renovate-config-validator || true":                                           Advisory,
		"run: npx --yes --package renovate -- renovate-config-validator --version":                                         "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  renovate-config:
    steps:
      - `+step+`
`)
		assert.Equal(t, expected, verdicts["Linter"], step)
	}
}

// Kover's Gradle tasks measure coverage; on a pull_request workflow they enforce.
func TestKoverGradesEnforcing(t *testing.T) {
	for _, run := range []string{
		"./gradlew koverXmlReport",
		`bash -c "./gradlew :app:koverXmlReportDebug"`,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  coverage:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, Enforcing, verdicts["Coverage"], run)
	}
}

func TestGcovrGradesByTriggers(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"gcovr --root . --xml-pretty -o coverage.xml":         Enforcing,
		"gcovr -r . --fail-under-line 80":                     Enforcing,
		"uv run --locked gcovr --root . --txt":                Enforcing,
		"gcovr --root . --xml-pretty -o coverage.xml || true": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  coverage:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Coverage"], run)
	}
}

// Behat and Codeception exit 1 on a failing test, except Codeception with
// --no-exit, which always exits 0.
func TestBehatAndCodeceptionGradeByExitCode(t *testing.T) {
	runWorkflow := func(run string) string {
		return `
on: pull_request
jobs:
  ci:
    steps:
      - run: ` + run + `
`
	}
	for run, expected := range map[string]Verdict{
		"vendor/bin/behat --strict":                    Enforcing,
		"vendor/bin/codecept run":                      Enforcing,
		"vendor/bin/codecept run acceptance --no-exit": Advisory,
		"vendor/bin/behat || true":                     Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", runWorkflow(run))
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}

	assessments := gradeFileAssessments(t, parser.NewGithubParser(), ".github/workflows/ci.yml",
		runWorkflow("vendor/bin/codecept run acceptance --no-exit"))
	assert.Contains(t, assessments["Unit Tests"].Repair,
		"remove `--no-exit` from the Codeception command", "repair")
}

func TestGcovrActionGradesEnforcing(t *testing.T) {
	for _, with := range []string{
		"",
		"\n        with:\n          fail-under-line: 80",
	} {
		t.Run(with, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  coverage:
    steps:
      - uses: threeal/gcovr-action@v1.2.0`+with+`
`)
			assert.Equal(t, Enforcing, verdicts["Coverage"])
		})
	}
}

// oasdiff exits 0 on breaking changes unless --fail-on or -o is given.
func TestOasdiffExitsZeroUnlessFailOn(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"oasdiff breaking base.yaml revision.yaml":                             Advisory,
		"oasdiff breaking --fail-on ERR base.yaml revision.yaml":               Enforcing,
		"oasdiff breaking -o WARN base.yaml revision.yaml":                     Enforcing,
		"oasdiff breaking-files openapi.yaml --base origin/main --fail-on ERR": Enforcing,
		"oasdiff --config ci/oasdiff.yaml breaking base.yaml revision.yaml":    Unknown,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  api:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// oasdiff/oasdiff-action/breaking exits 0 unless fail-on is set.
func TestOasdiffActionFailOnGradesAdvisory(t *testing.T) {
	for _, tc := range []struct {
		name     string
		uses     string
		input    string
		expected Verdict
	}{
		{
			name:     "fail-on ERR is enforcing",
			uses:     "oasdiff/oasdiff-action/breaking@v0",
			input:    "fail-on: ERR",
			expected: Enforcing,
		},
		{
			name:     "fail-on warn is enforcing",
			uses:     "oasdiff/oasdiff-action/breaking@v0",
			input:    "fail-on: warn",
			expected: Enforcing,
		},
		{
			name:     "without fail-on is advisory",
			uses:     "oasdiff/oasdiff-action/breaking@v0",
			expected: Advisory,
		},
		{
			name:     "dynamic fail-on is unknown",
			uses:     "oasdiff/oasdiff-action/breaking@v0",
			input:    "fail-on: ${{ inputs.fail-on }}",
			expected: Unknown,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  api:
    steps:
      - uses: ` + tc.uses + `
        with:
          base: base.yaml
          revision: revision.yaml
`
			if tc.input != "" {
				workflow += "          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

func TestCargoMiriUnitTests(t *testing.T) {
	for _, tc := range []struct {
		name     string
		run      string
		expected Verdict
		present  bool
	}{
		{
			name:     "cargo miri test is enforcing",
			run:      "cargo miri test -p bevy_ecs",
			expected: Enforcing,
			present:  true,
		},
		{
			name:     "cargo miri nextest run is enforcing",
			run:      "cargo miri nextest run",
			expected: Enforcing,
			present:  true,
		},
		{
			name:    "cargo miri setup alone adds no verdict",
			run:     "cargo miri setup",
			present: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  miri:
    steps:
      - run: ` + tc.run + `
`
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			verdict, ok := verdicts["Unit Tests"]
			assert.Equal(t, tc.present, ok)
			if tc.present {
				assert.Equal(t, tc.expected, verdict)
			}
		})
	}
}

func TestPythonUnittestInterpreterFlagsGradeEnforcing(t *testing.T) {
	for _, run := range []string{
		"python -B -m unittest discover -s tests",
		"python3 -W ignore -m unittest",
		"python -X dev -m unittest",
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  checks:
    steps:
      - run: `+run+`
`)
			assert.Equal(t, Enforcing, verdicts["Unit Tests"], run)
		})
	}
}

func TestXcodebuildTestGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		`xcodebuild -scheme App -destination "platform=iOS Simulator,name=iPhone 16" test`: Enforcing,
		"xcodebuild test-without-building -scheme App":                                     Enforcing,
		"xcodebuild -scheme App test || true":                                              Advisory,
		"xcodebuild build-for-testing -scheme App":                                         "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  ios:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

// editorconfig-checker exits 1 on any violation, but -fix repairs most of them
// before checking. Its action only puts the binary on PATH, so alone it checks
// nothing, even in a workflow named after the tool.
func TestEditorconfigCheckerGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"editorconfig-checker":                        Enforcing,
		"editorconfig-checker -format github-actions": Enforcing,
		"xargs ec/bin/ec-linux-amd64 -v":              Enforcing,
		"editorconfig-checker -fix":                   Advisory,
		"editorconfig-checker --fix":                  Advisory,
		"editorconfig-checker -fix=true":              Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  editorconfig:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}

	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
name: editorconfig-checker
on: pull_request
jobs:
  editorconfig:
    steps:
      - uses: editorconfig-checker/action-editorconfig-checker@v3.0.0
`)
	assert.NotContains(t, verdicts, "Linter")
}

// cargo-semver-checks fails on a breaking API change unless the release is
// major, which accepts any breaking change.
func TestCargoSemverChecksGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default is enforcing", expected: Enforcing},
		{name: "release-type minor is enforcing", input: "release-type: minor", expected: Enforcing},
		{name: "release-type major is advisory", input: "release-type: major", expected: Advisory},
		{name: "expression is unknown", input: "release-type: ${{ inputs.level }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  semver:
    steps:
      - uses: obi1kenobi/cargo-semver-checks-action@v2
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
	for run, expected := range map[string]Verdict{
		"cargo semver-checks --workspace":          Enforcing,
		"cargo semver-checks --release-type major": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  semver:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// R CMD check fails on a failing test, and r-lib/actions/check-r-package, which
// runs it, fails the step on a finding unless error-on is "never". With
// --no-tests the tests do not run. The job is not named test, which would count
// on its own. "" is no Unit Tests verdict.
func TestRCmdCheckGradesCorrectly(t *testing.T) {
	const action = "uses: r-lib/actions/check-r-package@v2"
	for _, tc := range []struct {
		name     string
		step     string
		input    string
		expected Verdict
	}{
		{name: "the action stops on a warning by default", step: action, expected: Enforcing},
		{name: "error-on error is enforcing", step: action, input: `error-on: '"error"'`, expected: Enforcing},
		{name: "error-on note is enforcing", step: action, input: `error-on: '"note"'`, expected: Enforcing},
		{name: "error-on never is advisory", step: action, input: `error-on: '"never"'`, expected: Advisory},
		{name: "error-on never in single quotes is advisory", step: action, input: `error-on: "'never'"`, expected: Advisory},
		{name: "error-on expression is unknown", step: action, input: `error-on: ${{ runner.os == 'Windows' && '"never"' || '"warning"' }}`, expected: Unknown},
		{name: "args with --no-tests runs no test", step: action, input: `args: 'c("--no-manual", "--no-tests")'`, expected: ""},
		{name: "the command is enforcing", step: `run: R CMD check --as-cran "$install_file.tar.gz"`, expected: Enforcing},
		{name: "the command swallowed is advisory", step: "run: R CMD check pkg.tar.gz || true", expected: Advisory},
		{name: "the command with --no-tests", step: "run: R CMD check --no-manual --no-tests --as-cran workflowr_*.tar.gz", expected: ""},
		{name: "R CMD build", step: "run: R CMD build .", expected: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  rcmdcheck:
    steps:
      - ` + tc.step + "\n"
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Unit Tests"])
		})
	}
}

func TestRLintrAndTestthatGradeCorrectly(t *testing.T) {
	for name, tc := range map[string]struct {
		step     string
		category string
		expected Verdict
	}{
		"lintr shell Rscript with env true": {
			step:     "shell: Rscript {0}\n        env:\n          LINTR_ERROR_ON_LINT: true\n        run: lintr::lint_package()",
			category: "Linter",
			expected: Enforcing,
		},
		"lintr Rscript -e with env true": {
			step:     "env:\n          LINTR_ERROR_ON_LINT: true\n        run: Rscript -e 'lintr::lint_package()'",
			category: "Linter",
			expected: Enforcing,
		},
		"lintr inline env true": {
			step:     `run: LINTR_ERROR_ON_LINT=true Rscript -e 'lintr::lint_dir("R")'`,
			category: "Linter",
			expected: Enforcing,
		},
		"lintr shell Rscript without env": {
			step:     "shell: Rscript {0}\n        run: lintr::lint_package()",
			category: "Linter",
			expected: Advisory,
		},
		"lintr shell Rscript with env false": {
			step:     "shell: Rscript {0}\n        env:\n          LINTR_ERROR_ON_LINT: false\n        run: lintr::lint_package()",
			category: "Linter",
			expected: Advisory,
		},
		"lintr shell Rscript with env 1": {
			step:     "shell: Rscript {0}\n        env:\n          LINTR_ERROR_ON_LINT: \"1\"\n        run: lintr::lint_package()",
			category: "Linter",
			expected: Advisory,
		},
		"lintr script with seq does not trigger q(": {
			step:     "shell: Rscript {0}\n        run: |\n          lintr::lint_package()\n          seq(1, 3)",
			category: "Linter",
			expected: Advisory,
		},
		"lintr devtools script with stop": {
			step:     "shell: Rscript {0}\n        run: |\n          out <- lintr::lint_package()\n          print(out)\n          if (length(out)) stop(\"lints found\")",
			category: "Linter",
			expected: Unknown,
		},
		"lintr with env true swallowed": {
			step:     "env:\n          LINTR_ERROR_ON_LINT: true\n        run: Rscript -e 'lintr::lint_package()' || true",
			category: "Linter",
			expected: Advisory,
		},
		"install.packages lintr": {
			step:     `run: Rscript -e 'install.packages("lintr")'`,
			category: "Linter",
			expected: "",
		},
		"testthat R -e": {
			step:     `run: R -e 'testthat::test_local()'`,
			category: "Unit Tests",
			expected: Enforcing,
		},
		"testthat shell Rscript": {
			step:     "shell: Rscript {0}\n        run: testthat::test_local()",
			category: "Unit Tests",
			expected: Enforcing,
		},
		"testthat stop_on_failure FALSE": {
			step:     `run: Rscript -e 'testthat::test_local(stop_on_failure = FALSE)'`,
			category: "Unit Tests",
			expected: Advisory,
		},
		"devtools::test default": {
			step:     `run: Rscript -e 'devtools::test()'`,
			category: "Unit Tests",
			expected: Advisory,
		},
		"devtools::test stop_on_failure TRUE": {
			step:     `run: Rscript -e 'devtools::test(stop_on_failure = TRUE)'`,
			category: "Unit Tests",
			expected: Enforcing,
		},
		"devtools::test shell Rscript with quit": {
			step:     "shell: Rscript {0}\n        run: |\n          res <- devtools::test()\n          if (any(as.data.frame(res)$failed > 0)) quit(status = 1)",
			category: "Unit Tests",
			expected: Unknown,
		},
		"devtools::install": {
			step:     `run: Rscript -e 'devtools::install()'`,
			category: "Unit Tests",
			expected: "",
		},
		"R CMD check still enforcing": {
			step:     `run: R CMD check --as-cran "$install_file.tar.gz"`,
			category: "Unit Tests",
			expected: Enforcing,
		},
	} {
		t.Run(name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  rcheck:
    steps:
      - `+tc.step+`
`)
			assert.Equal(t, tc.expected, verdicts[tc.category])
		})
	}
}

// appstreamcli validate fails on errors and warnings; desktop-file-validate
// exits 1 on errors.
func TestDesktopMetadataValidatorsGradeEnforcing(t *testing.T) {
	for _, run := range []string{
		"appstreamcli validate --no-net assets/app.metainfo.xml",
		"desktop-file-validate assets/app.desktop",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  metadata:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, Enforcing, verdicts["Linter"], run)
	}
}

func TestAppstreamcliComposeIsNotALinter(t *testing.T) {
	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  metadata:
    steps:
      - run: appstreamcli compose .
`)
	assert.NotContains(t, verdicts, "Linter")
}

func TestCodSpeedGradesCorrectly(t *testing.T) {
	for name, tc := range map[string]struct {
		step     string
		expected Verdict
	}{
		"action is enforcing": {
			step: `      - uses: CodSpeedHQ/action@v5
        with:
          mode: simulation
          run: cargo codspeed run`,
			expected: Enforcing,
		},
		"action with continue-on-error is advisory": {
			step: `      - uses: CodSpeedHQ/action@v5
        continue-on-error: true
        with:
          mode: simulation
          run: cargo codspeed run`,
			expected: Advisory,
		},
		"cli run is enforcing": {
			step:     "      - run: codspeed run --mode simulation -- pytest tests/ --codspeed",
			expected: Enforcing,
		},
		"cli run swallowed is advisory": {
			step:     "      - run: codspeed run --mode simulation -- pytest tests/ --codspeed || true",
			expected: Advisory,
		},
		"bare cargo codspeed run is not matched": {
			step:     "      - run: cargo codspeed run",
			expected: Verdict(""),
		},
	} {
		t.Run(name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  bench:
    steps:
`+tc.step+"\n")
			assert.Equal(t, tc.expected, verdicts["Performance Testing"])
		})
	}
}

// Plumber fails below its gate unless soft-fail is true; min-points and
// min-score only move the gate.
func TestPlumberSoftFailInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		step     string
		expected Verdict
	}{
		{name: "default is enforcing", step: "uses: getplumber/plumber@v0.7.24", expected: Enforcing},
		{name: "min-points is enforcing", step: "uses: getplumber/plumber@v0.7.24\n        with:\n          min-points: 85", expected: Enforcing},
		{name: "soft-fail false is enforcing", step: "uses: getplumber/plumber@v0.7.24\n        with:\n          soft-fail: false", expected: Enforcing},
		{name: "soft-fail true is advisory", step: "uses: getplumber/plumber@v0.7.24\n        with:\n          soft-fail: true", expected: Advisory},
		{name: "expression is unknown", step: "uses: getplumber/plumber@v0.7.24\n        with:\n          soft-fail: ${{ inputs.soft }}", expected: Unknown},
		{name: "analyze command is enforcing", step: "run: plumber analyze", expected: Enforcing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `on: pull_request
jobs:
  ci-security:
    steps:
      - `+tc.step+`
`)
			assert.Equal(t, tc.expected, verdicts["Workflow Security"])
		})
	}
}

// gh actions-lock checks the lockfile only with one of these three flags;
// without them it updates the file.
func TestGhActionsLockGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"gh actions-lock --verify":                                 Enforcing,
		"gh actions-lock --verify-local":                           Enforcing,
		"gh actions-lock --no-fix":                                 Enforcing,
		"gh actions-lock --verify || true":                         Advisory,
		"gh actions-lock":                                          "",
		"gh extension install github/gh-actions-lock --pin v0.4.1": "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lockfile:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Workflow Security"], run)
	}
}

// The action passes its args input to the command and defaults to --verify.
func TestGhActionsLockActionArgsInputGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "default is enforcing", expected: Enforcing},
		{name: "another input is enforcing", input: "token: ${{ steps.app-token.outputs.token }}", expected: Enforcing},
		{name: "verify is enforcing", input: "args: --no-interactive --verify", expected: Enforcing},
		{name: "verify on its own line is enforcing", input: "args: |\n            --verify\n            .github/workflows/ci.yml", expected: Enforcing},
		{name: "verify=true is enforcing", input: "args: --verify=true", expected: Enforcing},
		{name: "verify-local is enforcing", input: "args: --verify-local", expected: Enforcing},
		{name: "no-fix is enforcing", input: "args: --no-fix", expected: Enforcing},
		{name: "verify=false is advisory", input: "args: --verify=false", expected: Advisory},
		{name: "an update is advisory", input: "args: --no-interactive --no-onboard", expected: Advisory},
		{name: "expression is unknown", input: "args: ${{ inputs.args }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  lockfile:
    steps:
      - uses: github/gh-actions-lock@verify/v0.5.1
`
			if tc.input != "" {
				workflow += "        with:\n          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Workflow Security"])
		})
	}
}

func TestCpplintGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"cpplint --recursive src":                  Enforcing,
		"pipx run cpplint --quiet --recursive src": Enforcing,
		"python3 scripts/cpplint/cpplint.py --recursive --output=junit . 2> cpplint_errors.xml": Enforcing,
		"cpplint --recursive src || true": Advisory,
		"pip install cpplint":             "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  cpp:
    steps:
      - run: `+run+`
`)
		if expected == "" {
			assert.NotContains(t, verdicts, "Linter", run)
			continue
		}
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestCpplintActionReviewdogFlagsGradesCorrectly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		expected Verdict
	}{
		{name: "without reviewdog_flags is advisory", expected: Advisory},
		{name: "fail-level error is enforcing", input: "reviewdog_flags: -fail-level=error", expected: Enforcing},
		{name: "fail-on-error is enforcing", input: "reviewdog_flags: -fail-on-error", expected: Enforcing},
		{name: "fail-level none is advisory", input: "reviewdog_flags: -fail-level=none", expected: Advisory},
		{name: "dynamic reviewdog_flags is unknown", input: "reviewdog_flags: ${{ inputs.flags }}", expected: Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := `on: pull_request
jobs:
  cpp:
    steps:
      - uses: reviewdog/action-cpplint@v1.14.0
        with:
          github_token: ${{ secrets.GITHUB_TOKEN }}
`
			if tc.input != "" {
				workflow += "          " + tc.input + "\n"
			}
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow)
			assert.Equal(t, tc.expected, verdicts["Linter"])
		})
	}
}

func TestReportGeneratorCoverageGradesEnforcing(t *testing.T) {
	for _, tc := range []struct {
		step     string
		expected Verdict
	}{
		{"run: reportgenerator -reports:coverage.cobertura.xml -targetdir:coveragereport", Enforcing},
		{"uses: danielpalme/ReportGenerator-GitHub-Action@v5", Enforcing},
		{"uses: irongut/CodeCoverageSummary@v1.3.0", Enforcing},
		{"run: dotnet tool install -g dotnet-reportgenerator-globaltool", ""},
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  check:
    steps:
      - `+tc.step+`
`)
		if tc.expected == "" {
			assert.NotContains(t, verdicts, "Coverage", tc.step)
			continue
		}
		assert.Equal(t, tc.expected, verdicts["Coverage"], tc.step)
	}
}

// lcov --capture, grcov and kcov collect coverage; lcov's other modes only
// process data already captured, and installing grcov is not a coverage run.
func TestLcovGrcovKcovCoverageGradesEnforcing(t *testing.T) {
	for _, tc := range []struct {
		step     string
		expected Verdict
	}{
		{"run: sudo lcov --capture --directory . --output-file coverage.info", Enforcing},
		{"run: RUSTUP_TOOLCHAIN=nightly grcov . --binary-path ./target/debug/ -o lcov.info", Enforcing},
		{"run: kcov --include-pattern=src coverage ./tests/run.sh", Enforcing},
		{`run: lcov --remove coverage.info "/usr/*" -o coverage.info`, ""},
		{"run: cargo install grcov", ""},
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  check:
    steps:
      - `+tc.step+`
`)
		if tc.expected == "" {
			assert.NotContains(t, verdicts, "Coverage", tc.step)
			continue
		}
		assert.Equal(t, tc.expected, verdicts["Coverage"], tc.step)
	}
}

// Rector fails only in a dry run (--dry-run or -n). Without it Rector rewrites
// the files and exits 0, so it is not a linter step.
func TestRectorGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"vendor/bin/rector process --dry-run --ansi":                           Enforcing,
		"php vendor/bin/rector process --config .rector.php --dry-run || true": Advisory,
		"vendor/bin/rector process --no-diffs":                                 "",
		"composer require --dev rector/rector":                                 "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  refactor:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// PHP-CS-Fixer fails only in check mode: the check command or fix --dry-run.
// Plain fix rewrites the files and exits 0, so it is not a linter step.
func TestPhpCsFixerGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"vendor/bin/php-cs-fixer fix --dry-run --diff": Enforcing,
		"vendor/bin/php-cs-fixer check --diff":         Enforcing,
		"vendor/bin/php-cs-fixer check --diff || true": Advisory,
		"vendor/bin/php-cs-fixer fix":                  "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// PHPMD exits 2 on rule violations, unless told to ignore them.
func TestPhpmdGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"vendor/bin/phpmd src text phpmd.xml":                                          Enforcing,
		"php vendor/bin/phpmd src github phpmd.xml --baseline-file phpmd.baseline.xml": Enforcing,
		"vendor/bin/phpmd src text phpmd.xml --ignore-violations-on-exit":              Advisory,
		"vendor/bin/phpmd src text phpmd.xml || true":                                  Advisory,
		"vendor/bin/phpmd src text phpmd.xml --generate-baseline":                      "",
		"cat phpmd.xml": "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestQltyGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"qlty check --all": Enforcing,
		"~/.qlty/bin/qlty check --upstream origin/main --no-formatters":  Enforcing,
		"qlty check --no-fail --no-formatters --sarif . > results.sarif": Advisory,
		"~/.qlty/bin/qlty check || true":                                 Advisory,
		"qlty smells --all":                                              "",
		"qlty fmt":                                                       "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  lint:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

// CSharpier exits 1 when a file is not formatted: `csharpier check`, or
// `--check` before 1.0. `csharpier format` rewrites the files instead.
func TestCSharpierGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"dotnet csharpier check .": Enforcing,
		`if ! dotnet csharpier check .; then echo "::error::run dotnet csharpier format ."; exit 1; fi`: Enforcing,
		"dotnet tool run csharpier check . || true":                                                     Advisory,
		"dotnet csharpier format .":                                                                     "",
		"dotnet tool install --global csharpier":                                                        "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  format:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestLeinAndWasmPackTestGradeCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"lein test": Enforcing,
		"WASM_BINDGEN_TEST_TIMEOUT=300 wasm-pack test --headless --firefox": Enforcing,
		"wasm-pack test --node || true":                                     Advisory,
		"wasm-pack build --target web":                                      "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  build:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

// crystal spec exits non-zero when a spec fails, and Ameba exits 1 on any
// issue (both CLI and crystal-ameba/github-action). Building Ameba is not a run.
func TestCrystalSpecAndAmebaGradeCorrectly(t *testing.T) {
	for _, tc := range []struct {
		step     string
		category string
		expected Verdict
	}{
		{"run: crystal spec", "Unit Tests", Enforcing},
		{"run: crystal spec || true", "Unit Tests", Advisory},
		{"run: bin/ameba", "Linter", Enforcing},
		{"uses: crystal-ameba/github-action@v1", "Linter", Enforcing},
		{"run: crystal build lib/ameba/bin/ameba.cr -o bin/ameba", "Linter", ""},
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  crystal:
    steps:
      - `+tc.step+`
`)
		assert.Equal(t, tc.expected, verdicts[tc.category], tc.step)
	}
}

// ng test and ng lint exit non-zero on a failure; ng lint --force exits 0
// even with lint errors, so it is only advisory.
func TestAngularNgTestAndNgLintGradeCorrectly(t *testing.T) {
	for _, tc := range []struct {
		step     string
		category string
		expected Verdict
	}{
		{"run: npx ng test --watch=false --browsers=ChromeHeadless", "Unit Tests", Enforcing},
		{`run: CHROME_BIN="$CHROME_BIN" npx ng test --watch=false`, "Unit Tests", Enforcing},
		{"run: ng test || true", "Unit Tests", Advisory},
		{"run: yarn ng lint", "Linter", Enforcing},
		{"run: ng lint --force", "Linter", Advisory},
		{"run: ng build", "Unit Tests", ""},
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  angular:
    steps:
      - `+tc.step+`
`)
		assert.Equal(t, tc.expected, verdicts[tc.category], tc.step)
	}
}

// Robot Framework (robot, pabot) exits with the number of failed tests;
// --nostatusrc makes it exit 0 and --dryrun only validates the suite.
func TestRobotFrameworkGradesByExitCode(t *testing.T) {
	workflow := func(run string) string {
		return "on: pull_request\njobs:\n  acceptance:\n    steps:\n      - run: " + run + "\n"
	}
	for run, expected := range map[string]Verdict{
		"robot --outputdir results tests/":                             Enforcing,
		"pabot --processes 4 -d results tests":                         Enforcing,
		"uv run pabot --processes 4 -d ./reports --nostatusrc ./tests": Advisory,
		"robot tests || true":                                          Advisory,
		"robot --dryrun tests":                                         "",
		"pip install robotframework robotframework-pabot":              "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", workflow(run))
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}

	repair := gradeFileAssessments(t, parser.NewGithubParser(), ".github/workflows/ci.yml",
		workflow("uv run pabot --processes 4 -d ./reports --nostatusrc ./tests"))["Unit Tests"].Repair
	assert.Contains(t, repair, "remove `--nostatusrc`")
}

func TestOPATestAndRegalGradeCorrectly(t *testing.T) {
	for _, tc := range []struct {
		step     string
		category string
		expected Verdict
	}{
		{"run: opa test policies/ tests/ -v", "Unit Tests", Enforcing},
		{"run: if ! opa test $dir/ -v --format pretty; then exit 1; fi", "Unit Tests", Enforcing},
		{"run: opa test policies || true", "Unit Tests", Advisory},
		{"run: regal lint --format=github policies", "Linter", Enforcing},
		{"run: regal lint policies || true", "Linter", Advisory},
		{"uses: open-policy-agent/setup-regal@v2", "Linter", ""},
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  rego:
    steps:
      - `+tc.step+`
`)
		assert.Equal(t, tc.expected, verdicts[tc.category], tc.step)
	}
}

// dependency-cruiser fails on violations only with a reporting output type;
// graph output, --init and depcruise-baseline exit 0 whatever they find.
func TestDependencyCruiserGradesCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"npx depcruise src --config .dependency-cruiser.js":            Enforcing,
		"npx depcruise src --output-type err-long":                     Enforcing,
		"npx depcruise src --output-type dot | dot -T svg > graph.svg": "",
		"npx depcruise --init":                                         "",
		"npx depcruise-baseline src":                                   "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  architecture:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestTurborepoTasksGradeCorrectly(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"pnpm turbo run test":                       Enforcing,
		"npx turbo test":                            Enforcing,
		"turbo run build lint test":                 Enforcing,
		"turbo run test:unit --filter=./packages/*": Enforcing,
		"bunx turbo@2.10.2 run test --affected":     Enforcing,
		"turbo run --filter=app test":               Enforcing,
		"turbo run app#test":                        Enforcing,
		"pnpm turbo run test || true":               Advisory,
		"turbo prune test --docker":                 "",
		"turbo gen workspace --name test":           "",
		"turbo run lint --filter=test":              "",
		"turbo run build && docker build test":      "",
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  build:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Unit Tests"], run)
	}
}

func TestTurborepoPreservesPrettierCheckArguments(t *testing.T) {
	verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  check:
    steps:
      - run: turbo run prettier -- --check
`)
	assert.Equal(t, Enforcing, verdicts["Linter"])
}

// Without --validate, cffconvert 2.0.0 exits 0 even on an invalid
// CITATION.cff, so a conversion step gates nothing.
func TestCffconvertExitsZeroUnlessValidate(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"cffconvert --validate":                                                Enforcing,
		"cffconvert --infile CITATION.cff --validate":                          Enforcing,
		"docker run --rm -v $PWD:/app citationcff/cffconvert:2.0.0 --validate": Enforcing,
		"cffconvert -i CITATION.cff -f zenodo -o .zenodo.json":                 Advisory,
		"cffconvert": Advisory,
	} {
		verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  citation:
    steps:
      - run: `+run+`
`)
		assert.Equal(t, expected, verdicts["Linter"], run)
	}
}

func TestCffconvertActionArguments(t *testing.T) {
	const action = "citation-file-format/cffconvert-github-action@2.0.0"
	tests := []struct {
		name     string
		uses     string
		options  string
		expected Verdict
	}{
		{"validate", action, "        with:\n          args: \"--validate\"\n", Enforcing},
		{"validate in the Docker image", "docker://citationcff/cffconvert:2.0.0", "        with:\n          args: \"--validate\"\n", Enforcing},
		{"no arguments", action, "", Advisory},
		{"convert", action, "        with:\n          args: \"--infile ./CITATION.cff --format zenodo --outfile .zenodo.json\"\n", Advisory},
		{"expression", action, "        with:\n          args: ${{ inputs.args }}\n", Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/cffconvert.yml", `
name: cffconvert
on: pull_request
jobs:
  validate:
    steps:
      - uses: `+tt.uses+`
`+tt.options)
			assert.Equal(t, tt.expected, verdicts["Linter"])
		})
	}
}
