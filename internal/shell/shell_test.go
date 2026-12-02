package shell_test

import (
	"strings"
	"testing"
	"time"

	"github.com/MustacheCase/zanadir/internal/shell"
	"github.com/stretchr/testify/assert"
)

func TestCommands(t *testing.T) {
	assert.Equal(t, []string{"set -e", "make lint", "true", "cat a", "grype", "go test  \t ./...", "echo done"},
		shell.Commands("set -e\n# gitleaks is disabled for now\nmake lint || true; cat a | grype\n\ngo test \\\n\t ./... && echo done"))
	assert.Nil(t, shell.Commands(" \n "))
}

// A bash backtick that opens a substitution has no space before it.
func TestCommandsJoinPowerShellContinuations(t *testing.T) {
	assert.Equal(t, []string{"Invoke-Pester   -Path tests   -CI", "echo done"},
		shell.Commands("Invoke-Pester `\n  -Path tests `\n  -CI\necho done"))
	assert.Equal(t, []string{"Invoke-Pester   -CI"}, shell.Commands("Invoke-Pester `\r\n  -CI"))
	assert.Equal(t, []string{"now=`\ndate`"}, shell.Commands("now=`\ndate`"))
	assert.Equal(t, []string{"Invoke-ScriptAnalyzer -Path .   -EnableExit"}, shell.Lines("Invoke-ScriptAnalyzer -Path . `\n  -EnableExit"))
}

func TestWords(t *testing.T) {
	assert.Equal(t, []string{"make", "lint"}, shell.Words("sudo CI=1 GOFLAGS=-mod=mod make lint"))
	assert.Empty(t, shell.Words("FOO=bar"))
}

func TestAssigns(t *testing.T) {
	for command, want := range map[string]bool{
		"CI=1 make lint":             true,
		"GOFLAGS=-mod=mod CI=1 make": true,
		"sudo CI=1 make lint":        true,
		"  CI=1 make lint  ":         true,
		"CI=1":                       true,
		"make lint CI=1":             false,
		"make CI=1 lint":             false,
		`echo "CI=1"`:                false,
		"CI=10 make lint":            false,
		"GOFLAGS=-mod=mod make lint": false,
		"sudo make lint":             false,
		"make lint":                  false,
		"":                           false,
	} {
		assert.Equal(t, want, shell.Assigns(command, "CI=1"), command)
	}
}

func TestNormalizeCommand(t *testing.T) {
	for command, want := range map[string]string{
		`"/tmp/my grant" check .`:                       `"/tmp/my grant" check .`,
		`"/tmp/grant/" check .`:                         `"/tmp/grant/" check .`,
		`"$RUNNER_TEMP/grant" check dir:.`:              `grant check dir:.`,
		`'/opt/my tools/grant' list`:                    `grant list`,
		`./bin/k6 run load.js`:                          `k6 run load.js`,
		`if ! sudo CI=1 "/opt/grant" check .`:           `if ! sudo CI=1 grant check .`,
		`TRIVY_EXIT_CODE=1 "./bin/trivy" fs "some dir"`: `TRIVY_EXIT_CODE=1 trivy fs "some dir"`,
		`git commit -m "bump grant"`:                    `git commit -m "bump grant"`,
		`"$TOOL" check .`:                               `"$TOOL" check .`,
		`"/bin/grant check .`:                           `"/bin/grant check .`,
		`"" check`:                                      `"" check`,
		``:                                              ``,

		// A rustup toolchain after cargo does not hide the sub-command (#752).
		`cargo +nightly fmt --all -- --check`:                         `cargo fmt --all -- --check`,
		`/home/runner/.cargo/bin/cargo +1.89.0 test --locked`:         `cargo test --locked`,
		`RUSTFLAGS=-Awarnings cargo +nightly-2025-11-12 test -p core`: `RUSTFLAGS=-Awarnings cargo test -p core`,
		`cargo +${{ env.RUST_VERSION_FMT }} fmt --all -- --check`:     `cargo fmt --all -- --check`,
		`cargo +${{ matrix.rust }}-x86_64-unknown-linux-gnu test`:     `cargo test`,
		`cargo +${{matrix.rust}}-${{ matrix.target }} test`:           `cargo test`,
		`cargo +${{ matrix.rust }}-${{ matrix.target }} test`:         `cargo test`,
		`cargo +${{matrix.rust}}-gnu test`:                            `cargo test`,
		`cargo +${{matrix.rust}} test`:                                `cargo test`,
		`cargo +${{ env.RUST_VERSION_FMT fmt`:                         `cargo +${{ env.RUST_VERSION_FMT fmt`,
		`cargo +nightly`:                                              `cargo`,
		`cargo + fmt`:                                                 `cargo + fmt`,
		`cargo fmt --check`:                                           `cargo fmt --check`,
		`echo +nightly`:                                               `echo +nightly`,
		`rustc +nightly --version`:                                    `rustc +nightly --version`,
	} {
		assert.Equal(t, want, shell.NormalizeCommand(command), command)
	}
}

func TestSwallowed(t *testing.T) {
	runs := func(command string) bool { return strings.Contains(command, "gitleaks") }
	for script, want := range map[string]bool{
		"gitleaks detect || true":                                                  true,
		"gitleaks detect || echo 'leaks found'":                                    true,
		"if ! gitleaks detect; then echo found; fi":                                true,
		"if gitleaks detect; then echo clean; fi":                                  true,
		"! gitleaks detect":                                                        true,
		"while ! gitleaks detect; do sleep 1; done":                                true,
		"set -e\ngitleaks detect --report r.json \\\n  || true":                    true,
		"gitleaks detect":                                                          false,
		"gitleaks detect || exit 1":                                                false,
		"gitleaks detect || exit $?":                                               false,
		"gitleaks detect || { echo 'leaks found'; exit 1; }":                       false,
		"gitleaks detect || false":                                                 false,
		"if ! gitleaks detect; then exit 1; fi":                                    false,
		"if ! gitleaks detect; then\n  failed=1\nfi\n[ -z \"$failed\" ] || exit 1": false,
		"if gitleaks detect; then echo clean; else return 1; fi":                   false,
		"gitleaks detect || true\ngitleaks detect --staged":                        false,
		"make || gitleaks detect":                                                  false,
		`if [ "$TOOL" = gitleaks ]; then make; fi`:                                 false,
		"pip install gitleaks || true":                                             false,
		"echo gitleaks || true":                                                    false,
		"# gitleaks detect || true":                                                false,
		"":                                                                         false,
		"if (gitleaks detect) { echo clean }":                                      true,
		"python -c \"\nprint(1)\n\" ; gitleaks detect || true":                     true,
		"bash -c '\ngitleaks detect --no-git\n' || true":                           false,
		// A ; or || inside a quoted script belongs to that script (#679).
		"bash -c 'gitleaks detect --no-git' || true":             true,
		"bash -c 'gitleaks detect --no-git; echo done' || true":  true,
		`sh -c "gitleaks detect && echo clean" || true`:          true,
		`bash -c "gitleaks detect \"a;b\"; echo done" || true`:   true,
		"bash -c 'gitleaks detect; echo done'":                   false,
		"bash -c 'echo a || true'; gitleaks detect":              false,
		`gitleaks detect --log-opts "a||b"`:                      false,
		"if (-not (gitleaks detect --report r.json)) { exit 1 }": false,
		"if(!(gitleaks detect)) { exit 1 }":                      false,
		"if (gitleaks detect); then exit 1; fi":                  false,
		// && splits a bash subshell condition, leaving "if (cd src" unclosed.
		"if (cd src && gitleaks detect); then echo clean; fi": false,
		"OUT=$(gitleaks detect)":                              false,
		"OUT=$(gitleaks detect) || true":                      true,
		"export OUT=$(gitleaks detect)":                       true,
		`echo "$(gitleaks detect)"`:                           true,

		// Under set +e only the last command, or one whose $? is read, can fail.
		"set +e\ngitleaks detect\necho done":                                                  true,
		"set +eo pipefail\ngitleaks detect\nset -e\nmake":                                     true,
		"set +e\nOUT=$(gitleaks detect)\nset -e\necho \"$OUT\"":                               true,
		"set +e\ngitleaks detect\nrc=$?\ncase $rc in 0|1) echo report ;; *) exit $rc ;; esac": true,
		"set +e\ngitleaks detect":                                                             false,
		"set +e\ngitleaks detect\nrc=$?\necho done\nexit $rc":                                 false,
		"set +e\ngitleaks detect\nrc=$?\ncase $rc in 0) ;; *) exit $rc ;; esac":               false,
		"set +e\nset -e\ngitleaks detect\necho done":                                          false,
		"set +o errexit\nset -o errexit\ngitleaks detect\necho done":                          false,
		"set -e\ngitleaks detect\necho done":                                                  false,
		"set +e\nif true; then\n  gitleaks detect\nfi":                                        false,
		"set +e\ngitleaks detect | tee log\nstatus=${PIPESTATUS[0]}\nexit \"$status\"":        false,
		"set +e\ncase $MODE in\n  all) gitleaks detect ;;\nesac\nrc=$?\nexit $rc":             false,
	} {
		assert.Equal(t, want, shell.Swallowed(script, runs), script)
	}
}

func TestSubstitutions(t *testing.T) {
	for command, want := range map[string]struct {
		inner  []string
		masked bool
	}{
		"OUT=$(gitleaks detect --source .)":       {[]string{"gitleaks detect --source ."}, false},
		`OUT="$(cd src && gitleaks detect)" make`: {[]string{"cd src && gitleaks detect"}, true},
		`echo "found: $(gitleaks detect)"`:        {[]string{"gitleaks detect"}, true},
		"$(go env GOPATH)/bin/gosec ./...":        {nil, true},
		"gosec $(pwd) $((1 + 2))":                 {nil, true},
		"echo '$(gitleaks detect)'":               {nil, true},
		"cd $(Build.SourcesDirectory)":            {nil, true},
	} {
		inner, masked := shell.Substitutions(command)
		assert.Equal(t, want.inner, inner, command)
		assert.Equal(t, want.masked, masked, command)
	}
}

func TestEndsRelaxed(t *testing.T) {
	assert.True(t, shell.EndsRelaxed("set +e\nmake lint"))
	assert.True(t, shell.EndsRelaxed("set -e\nset +o errexit"))
	assert.False(t, shell.EndsRelaxed("set +e\nmake lint\nset -euo pipefail"))
	assert.False(t, shell.EndsRelaxed("make lint"))
}

func TestPassive(t *testing.T) {
	for command, want := range map[string]bool{
		"chmod +x bin/grype":                 true,
		"python -m pip install bandit":       true,
		"uv tool install ruff":               true,
		"trivy --version":                    true,
		"npm run lint":                       false,
		"trivy fs --version-check .":         false,
		"go run ./cmd/gosec ./...":           false,
		"command -v shellcheck":              true,
		"readlink -f node_modules/vitest":    true,
		"command shellcheck x.sh":            false,
		"cargo +nightly install cargo-udeps": true,

		// A version or help check through a package runner runs no scan (#607).
		"npx eslint --version":                true,
		"npx --yes eslint --help":             true,
		"pnpm exec biome --version":           true,
		"pnpm dlx @lhci/cli@0.15.1 --help":    true,
		"yarn eslint --version":               true,
		"bunx eslint -V":                      true,
		"npm exec -- eslint --version":        true,
		"uvx ruff --version":                  true,
		"uv run ty --version":                 true,
		"uv tool run ruff --version":          true,
		"pipx run ruff --version":             true,
		"poetry run ruff --version":           true,
		"npx eslint .":                        false,
		"pnpm exec eslint --max-warnings 0 .": false,
		"uv run ruff check .":                 false,
		"npm run version":                     false,
		"pnpm run version":                    false,
		"yarn run version":                    false,
		"pnpm changeset version":              false,
		"npx lerna version":                   false,
		"npx eslint --version-check .":        false,

		// A runner flag's value is skipped too (#730).
		"npx -p eslint eslint --version":        true,
		"npx --package=eslint eslint --version": true,
		"uvx --from ruff-pkg ruff --version":    true,
		"uvx --with ruff-lsp ruff --version":    true,
		"uv tool run --from ruff-pkg ruff -V":   true,
		"uvx --from ruff-pkg ruff check .":      false,
		"npx -p eslint eslint .":                false,
	} {
		assert.Equal(t, want, shell.Passive(strings.Fields(command)), command)
	}
}

func TestCommandsRespectQuotesSubstitutionsCommentsAndHeredocs(t *testing.T) {
	assert.Equal(t, []string{`addlicense -c "A; B | C" .`, "echo $(date | tr a b)", "make build", "run `a | b`", "cat <<EOF", "make"},
		shell.Commands("addlicense -c \"A; B | C\" .\necho $(date | tr a b)\nmake build  # TODO: add gitleaks\nrun `a | b`\ncat <<EOF\n- id: gitleaks\nEOF\nmake"))
	assert.Equal(t, []string{`cat <<-'END' > f`, "ok"}, shell.Commands("cat <<-'END' > f\n  semgrep scan\n  END\nok"))
	assert.Equal(t, []string{"cat <<EOF"}, shell.Commands("cat <<EOF\nnever closed"))
	assert.Equal(t, []string{`echo 'it''s'`, `a\;b`, "x &"}, shell.Commands(`echo 'it''s'; a\;b; x &`))
	assert.Equal(t, []string{"echo ${#arr}", "curl https://x/#frag"}, shell.Commands("echo ${#arr}\ncurl https://x/#frag"))
}

func TestWordsKeepQuotesAndSubstitutionsWhole(t *testing.T) {
	assert.Equal(t, []string{"make", "lint"}, shell.Words("NODE=$(command -v node) make lint"))
	assert.Equal(t, []string{"git", "commit", "-m", `"bump golangci-lint"`}, shell.Words(`git commit -m "bump golangci-lint"`))
	assert.Equal(t, []string{"echo", "a"}, shell.Words("echo a # trailing"))
}

func TestInvoked(t *testing.T) {
	for command, want := range map[string]string{
		`addlicense -c "OpenSSF Scorecard Authors" .`:             "addlicense -c .",
		`git commit -m "chore: bump golangci-lint"`:               "git commit -m",
		"ct lint-and-install --charts helm/trivy":                 "ct lint-and-install --charts",
		"cargo build --bin ruff":                                  "cargo build --bin",
		"gh release view --repo gitleaks/gitleaks --json tagName": "gh release view --repo --json tagName",
		"docker build -t ghcr.io/aquasecurity/trivy:dev .":        "docker build -t .",
		`bash -c "gitleaks detect --no-git"`:                      `bash -c "gitleaks detect --no-git"`,
		`julia --project -e 'using Pkg; Pkg.test()'`:              `julia --project -e 'using Pkg; Pkg.test()'`,
		"docker run --rm -v \"$PWD:/src\" aquasec/trivy fs /src":  "docker run --rm -v aquasec/trivy fs /src",
		"python -m pyright src/requests/":                         "python -m pyright src/requests/",
		"npx eslint .":                                            "npx eslint .",
		"mvn org.owasp:dependency-check-maven:check":              "mvn org.owasp:dependency-check-maven:check",
		`sbt -v "+scalafmtCheckAll"`:                              `sbt -v "+scalafmtCheckAll"`,
		`./mill -ij1 "__.test"`:                                   `./mill -ij1 "__.test"`,
		`build/sbt -Dspark.version=3.5.0 "scalafixAll --check"`:   `build/sbt -Dspark.version=3.5.0 "scalafixAll --check"`,
		`git commit -m "sbt test"`:                                "git commit -m",
	} {
		assert.Equal(t, want, strings.Join(shell.Invoked(shell.Words(command)), " "), command)
	}
	assert.Nil(t, shell.Invoked(nil))
}

func TestATestOnlyComparesText(t *testing.T) {
	for _, command := range []string{`if [ "$PR_AUTHOR" != "trivy-bot" ]`, `[[ -f trivy.yaml ]]`, "test -x bin/grype", "!", "while"} {
		assert.True(t, shell.Passive(shell.Words(command)), command)
	}
	assert.False(t, shell.Passive(shell.Words("if gitleaks detect")))
}

func TestSwallowedCommand(t *testing.T) {
	assert.True(t, shell.SwallowedCommand("make lint || true", "make lint"))
	assert.True(t, shell.SwallowedCommand("if make lint; then echo ok; fi", "if make lint"))
	assert.False(t, shell.SwallowedCommand("make lint || exit 1", "make lint"))
	assert.False(t, shell.SwallowedCommand("make lint\nmake lint || true", "make lint"))
	assert.False(t, shell.SwallowedCommand("make test || true", "make lint"))
}

func TestSwallowedReadsALongScriptOnce(t *testing.T) {
	script := strings.Repeat("if trivy fs .; then echo ok; fi\n", 2000) + "trivy fs . || true"
	start := time.Now()
	swallowed, kept := shell.SwallowedCommands(script), 0
	for _, command := range shell.Commands(script) {
		if !swallowed(command) {
			kept++
		}
	}
	all := shell.Swallowed(script, func(c string) bool { return c == "trivy fs ." })
	elapsed := time.Since(start)
	assert.Equal(t, 4001, kept)
	assert.True(t, all)
	assert.False(t, shell.SwallowedCommands(script+"\nexit 1")("if trivy fs ."))
	assert.Less(t, elapsed, 2*time.Second)
}

func TestLines(t *testing.T) {
	script := "#!/bin/bash\nset -e\n\n  # a comment\nruff check . || true\ngo test \\\n  ./...\ncat > config.yml <<EOF\ngolangci-lint: yes\nEOF\nif ! mypy .; then exit 1; fi"
	assert.Equal(t, []string{"set -e", "ruff check . || true", "go test    ./...", "cat > config.yml <<EOF", "if ! mypy .; then exit 1; fi"}, shell.Lines(script))
	assert.Empty(t, shell.Lines("\n# only\n"))
}
