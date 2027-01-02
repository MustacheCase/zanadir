{
  "score": {
    "covered": 1,
    "total": 11
  },
  "platforms": [
    "github"
  ],
  "uncovered": [
    {
      "id": "SCA",
      "name": "SCA Open Source Tools",
      "description": "SCA tools help track open-source components and detect vulnerabilities.",
      "suggestions": [
        {
          "name": "Grype",
          "repository": "https://github.com/anchore/grype",
          "description": "A vulnerability scanner for container images and filesystems."
        },
        {
          "name": "Trivy",
          "repository": "https://github.com/aquasecurity/trivy",
          "description": "A simple and comprehensive vulnerability scanner for containers, Kubernetes, and code repositories."
        },
        {
          "name": "Snyk",
          "repository": "https://github.com/snyk/cli",
          "description": "A developer-first security tool that finds and automatically fixes vulnerabilities in dependencies."
        },
        {
          "name": "pip-audit",
          "repository": "https://github.com/pypa/pip-audit",
          "description": "Audits Python environments and requirements files against the Python Packaging Advisory Database.",
          "language": "Python"
        },
        {
          "name": "OSV-Scanner",
          "repository": "https://github.com/google/osv-scanner",
          "description": "Matches a project's lockfiles against the OSV database, which aggregates advisories across ecosystems."
        }
      ]
    },
    {
      "id": "Secrets Detection",
      "name": "Data Leakage \u0026 Secrets Detection",
      "description": "Tools that help detect sensitive information such as secrets, API keys, and credentials in source code and configurations.",
      "suggestions": [
        {
          "name": "Gitleaks",
          "repository": "https://github.com/gitleaks/gitleaks",
          "description": "A fast and configurable tool for detecting secrets in Git repositories."
        },
        {
          "name": "TruffleHog",
          "repository": "https://github.com/trufflesecurity/trufflehog",
          "description": "Searches through Git repositories for secrets and credentials using entropy analysis and pattern matching."
        },
        {
          "name": "GitGuardian CLI",
          "repository": "https://github.com/GitGuardian/ggshield",
          "description": "A CLI tool to prevent sensitive data leaks by scanning repositories, commits, and code."
        },
        {
          "name": "Detect-Secrets",
          "repository": "https://github.com/Yelp/detect-secrets",
          "description": "An enterprise-friendly tool to detect secrets in source code using pre-commit hooks."
        }
      ]
    },
    {
      "id": "License Compliance",
      "name": "License Compliance Tools",
      "description": "Tools for checking open-source license compliance and ensuring proper usage of dependencies.",
      "suggestions": [
        {
          "name": "FOSSA",
          "repository": "https://github.com/fossas/fossa-cli",
          "description": "An open-source license compliance and security scanner."
        },
        {
          "name": "Grant",
          "repository": "https://github.com/anchore/grant",
          "description": "Search an SBOM for licenses and the packages they belong to."
        }
      ]
    },
    {
      "id": "End Of Life",
      "name": "End-of-Life Package Checkers",
      "description": "Tools for identifying outdated or end-of-life software packages to ensure system security and compliance.",
      "suggestions": [
        {
          "name": "Trivy",
          "repository": "https://github.com/aquasecurity/trivy",
          "description": "Scans images and filesystems, and fails a build with --exit-on-eol once the operating system has reached end of life."
        },
        {
          "name": "Docker Scout",
          "repository": "https://github.com/docker/scout-action",
          "description": "Evaluates images against policies that include out-of-date and end-of-life base images, and recommends a supported replacement."
        },
        {
          "name": "HeroDevs CLI",
          "repository": "https://github.com/herodevs/cli",
          "description": "Scans a project or SBOM for end-of-life dependencies across ecosystems; the successor to xeol. Needs a free HeroDevs account and reports without failing the build."
        }
      ]
    },
    {
      "id": "Coverage",
      "name": "Code Coverage Tools",
      "description": "Tools for measuring code coverage to ensure testing completeness and software quality.",
      "suggestions": [
        {
          "name": "pytest-cov",
          "repository": "https://github.com/pytest-dev/pytest-cov",
          "description": "Measures coverage of a pytest run; --cov-fail-under fails the build below a set floor.",
          "language": "Python"
        },
        {
          "name": "Codecov",
          "repository": "https://github.com/codecov/codecov-action",
          "description": "A GitHub Action for integrating Codecov, a tool for measuring and analyzing code coverage."
        },
        {
          "name": "Coveralls",
          "repository": "https://github.com/coverallsapp/github-action",
          "description": "A GitHub Action for Coveralls, which tracks code coverage history and reports on coverage changes."
        }
      ]
    },
    {
      "id": "Linter",
      "name": "Linting Tools",
      "description": "Tools for static code analysis to ensure code quality, maintainability, and best practices compliance.",
      "suggestions": [
        {
          "name": "Pylint",
          "repository": "https://github.com/pylint-dev/pylint",
          "description": "A linting tool for Python to enforce coding standards and detect errors.",
          "language": "Python"
        },
        {
          "name": "Ruff",
          "repository": "https://github.com/astral-sh/ruff",
          "description": "A fast Python linter and formatter that replaces Flake8, isort and many of their plugins.",
          "language": "Python"
        },
        {
          "name": "Flake8",
          "repository": "https://github.com/PyCQA/flake8",
          "description": "A Python tool for checking the style and quality of code.",
          "language": "Python"
        },
        {
          "name": "OxSecurity MegaLinter",
          "repository": "https://github.com/oxsecurity/megalinter",
          "description": "A linter for multiple languages, formats, and configurations to ensure code quality across projects."
        }
      ]
    },
    {
      "id": "Performance Testing",
      "name": "Performance and Reliability Testing Tools",
      "description": "Tools for load, stress and reliability testing, to verify a system holds up under expected and peak traffic.",
      "suggestions": [
        {
          "name": "k6",
          "repository": "https://github.com/grafana/k6",
          "description": "Grafana k6 is an open-source, developer-friendly, and extensible load testing tool. k6 allows you to prevent performance issues and proactively improve reliability."
        },
        {
          "name": "JMeter",
          "repository": "https://github.com/apache/jmeter",
          "description": "An Apache project designed to load test functional behavior and measure performance, with support for various protocols and servers."
        },
        {
          "name": "Gatling",
          "repository": "https://github.com/gatling/gatling",
          "description": "A highly capable load testing tool built for continuous integration and testing web applications, with a focus on maintainability and developer productivity."
        },
        {
          "name": "Apache Bench",
          "repository": "https://httpd.apache.org/docs/2.4/programs/ab.html",
          "description": "A simple command line tool for benchmarking HTTP servers, part of the Apache HTTP server project, ideal for quick performance checks."
        },
        {
          "name": "Artillery",
          "repository": "https://github.com/artilleryio/artillery",
          "description": "An easy-to-use load testing and functional testing toolkit for testing microservices and APIs with support for multiple protocols."
        },
        {
          "name": "Taurus",
          "repository": "https://github.com/Blazemeter/taurus",
          "description": "Taurus is an open-source framework that runs JMeter, Gatling, Locust, and other load tests from YAML configuration. Configured pass/fail criteria can stop a run as failed; sample failures alone do not necessarily produce a non-zero exit code."
        }
      ]
    },
    {
      "id": "SAST",
      "name": "Static Application Security Testing",
      "description": "Tools that analyse source code for security flaws such as injection, unsafe deserialisation and hardcoded credentials, before the code ever runs.",
      "suggestions": [
        {
          "name": "Semgrep",
          "repository": "https://github.com/semgrep/semgrep",
          "description": "A fast multi-language static analysis engine with a large community rule registry."
        },
        {
          "name": "CodeQL",
          "repository": "https://github.com/github/codeql-action",
          "description": "GitHub's semantic code analysis engine, free for public repositories and wired into the Security tab."
        },
        {
          "name": "SonarQube",
          "repository": "https://github.com/SonarSource/sonarqube-scan-action",
          "description": "Static analysis for security and maintainability across more than twenty languages."
        },
        {
          "name": "Bandit",
          "repository": "https://github.com/PyCQA/bandit",
          "description": "A security linter for Python that flags common insecure constructs.",
          "language": "Python"
        }
      ]
    },
    {
      "id": "Supply Chain",
      "name": "Supply Chain Security and SBOM",
      "description": "Tools that record what a build contains and prove where it came from, so a compromised dependency or artifact can be traced rather than guessed at.",
      "suggestions": [
        {
          "name": "Syft",
          "repository": "https://github.com/anchore/syft",
          "description": "Generates an SBOM from container images and filesystems, in SPDX or CycloneDX format."
        },
        {
          "name": "CycloneDX",
          "repository": "https://github.com/cdxgen/cdxgen",
          "description": "Generates CycloneDX bills of materials across many language ecosystems."
        },
        {
          "name": "Cosign",
          "repository": "https://github.com/sigstore/cosign",
          "description": "Signs and verifies container images and artifacts, keylessly via Sigstore."
        },
        {
          "name": "GitHub Artifact Attestations",
          "repository": "https://github.com/actions/attest-build-provenance",
          "description": "Creates signed build provenance for artifacts directly from a workflow."
        }
      ]
    },
    {
      "id": "Workflow Security",
      "name": "Workflow Security and Hardening",
      "description": "Tools that check workflow definitions for unsafe triggers, unpinned actions, excessive permissions and script injection, or restrict network traffic during jobs.",
      "suggestions": [
        {
          "name": "zizmor",
          "repository": "https://github.com/zizmorcore/zizmor",
          "description": "Finds security problems in GitHub Actions workflows: unpinned actions, dangerous triggers, template injection and excessive permissions."
        },
        {
          "name": "actionlint",
          "repository": "https://github.com/rhysd/actionlint",
          "description": "Static checker for GitHub Actions workflows, covering syntax, expressions, shell scripts in run steps and action input validity."
        },
        {
          "name": "OpenSSF Scorecard",
          "repository": "https://github.com/ossf/scorecard-action",
          "description": "Grades a repository against supply-chain practices including pinned dependencies, token permissions and branch protection."
        },
        {
          "name": "poutine",
          "repository": "https://github.com/boostsecurityio/poutine",
          "description": "Finds vulnerabilities and misconfigurations in GitHub Actions and GitLab CI pipelines, such as injection from untrusted input, untrusted checkouts and unpinnable components."
        },
        {
          "name": "Harden-Runner",
          "repository": "https://github.com/step-security/harden-runner",
          "description": "Monitors outbound network traffic in GitHub Actions jobs and, with egress-policy: block (the default), refuses connections to endpoints not on an allowlist. Free for public repositories on GitHub-hosted runners; private repositories and self-hosted runners need a paid plan."
        }
      ]
    }
  ],
  "weakened": [],
  "notApplicable": [
    "IaC Security",
    "Agent Skill Security"
  ],
  "covered": [
    {
      "category": "Unit Tests",
      "verdict": "enforcing",
      "tools": [
        {
          "name": "a workflow or job named test",
          "verdict": "enforcing",
          "locations": [
            ".github/workflows/ci.yml"
          ]
        }
      ]
    }
  ]
}
