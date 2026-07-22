# Linux ARM64 Release Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a Linux ARM64 artifact to the existing GitHub Actions release workflow without changing the three existing AMD64 artifacts.

**Architecture:** Replace the Cartesian platform matrix with an explicit four-entry `matrix.include` list. Reuse the current build, ZIP, and release-upload steps so the new target follows exactly the same packaging path as existing targets.

**Tech Stack:** GitHub Actions YAML, Go 1.22 cross-compilation, PowerShell, Python 3 with PyYAML, Git, GitHub Actions REST API

---

### Task 1: Add the Linux ARM64 matrix target

**Files:**
- Modify: `.github/workflows/build.yml`

- [ ] **Step 1: Run a failing matrix requirement check**

```powershell
@'
from pathlib import Path
import yaml

workflow = yaml.safe_load(Path('.github/workflows/build.yml').read_text(encoding='utf-8'))
targets = workflow['jobs']['build-and-release']['strategy']['matrix'].get('include', [])
expected = [
    {'goos': 'linux', 'goarch': 'amd64'},
    {'goos': 'linux', 'goarch': 'arm64'},
    {'goos': 'windows', 'goarch': 'amd64'},
    {'goos': 'darwin', 'goarch': 'amd64'},
]
assert targets == expected, f'expected {expected}, got {targets}'
'@ | python -
```

Expected: FAIL because the current matrix has `goos` and `goarch` axes but no explicit `include` list.

- [ ] **Step 2: Replace the matrix with the explicit target list**

```yaml
    strategy:
      matrix:
        include:
          - goos: linux
            goarch: amd64
          - goos: linux
            goarch: arm64
          - goos: windows
            goarch: amd64
          - goos: darwin
            goarch: amd64
```

- [ ] **Step 3: Re-run the matrix requirement check**

```powershell
@'
from pathlib import Path
import yaml

workflow = yaml.safe_load(Path('.github/workflows/build.yml').read_text(encoding='utf-8'))
targets = workflow['jobs']['build-and-release']['strategy']['matrix'].get('include', [])
expected = [
    {'goos': 'linux', 'goarch': 'amd64'},
    {'goos': 'linux', 'goarch': 'arm64'},
    {'goos': 'windows', 'goarch': 'amd64'},
    {'goos': 'darwin', 'goarch': 'amd64'},
]
assert targets == expected, f'expected {expected}, got {targets}'
'@ | python -
```

Expected: PASS with exit code 0 and no assertion output.

- [ ] **Step 4: Check the workflow diff and whitespace**

```powershell
git diff --check
git diff -- .github/workflows/build.yml
```

Expected: no whitespace errors; the only workflow change is the explicit four-target matrix.

### Task 2: Verify the ARM64 build and repository tests

**Files:**
- Verify: `.github/workflows/build.yml`

- [ ] **Step 1: Cross-compile the Linux ARM64 executable**

```powershell
$artifactDir = Join-Path $env:TEMP 'gosql-executor-linux-arm64-verification'
New-Item -ItemType Directory -Force -Path $artifactDir | Out-Null
$env:CGO_ENABLED = '0'
$env:GOOS = 'linux'
$env:GOARCH = 'arm64'
go build -o (Join-Path $artifactDir 'gosql-executor') ./cmd
```

Expected: `go build` exits with code 0.

- [ ] **Step 2: Confirm the compiled binary architecture**

```powershell
go version -m (Join-Path $artifactDir 'gosql-executor')
```

Expected: output contains `GOOS=linux`, `GOARCH=arm64`, and `CGO_ENABLED=0`.

- [ ] **Step 3: Run all Go tests on the host target**

```powershell
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED -ErrorAction SilentlyContinue
go test ./...
```

Expected: all six packages pass compilation; packages may report `[no test files]`.

- [ ] **Step 4: Commit the workflow change**

```powershell
git add .github/workflows/build.yml
git commit -m "ci: add Linux ARM64 release build"
```

Expected: one commit containing only `.github/workflows/build.yml`.

### Task 3: Integrate, tag, and verify the GitHub release build

**Files:**
- Integrate: commits from `feat/linux-arm64-cicd` into `main`

- [ ] **Step 1: Merge the verified feature branch into local main**

From the primary worktree:

```powershell
git merge --ff-only feat/linux-arm64-cicd
```

Expected: local `main` fast-forwards to the workflow commit.

- [ ] **Step 2: Re-run verification from main**

```powershell
@'
from pathlib import Path
import yaml

workflow = yaml.safe_load(Path('.github/workflows/build.yml').read_text(encoding='utf-8'))
targets = workflow['jobs']['build-and-release']['strategy']['matrix'].get('include', [])
expected = [
    {'goos': 'linux', 'goarch': 'amd64'},
    {'goos': 'linux', 'goarch': 'arm64'},
    {'goos': 'windows', 'goarch': 'amd64'},
    {'goos': 'darwin', 'goarch': 'amd64'},
]
assert targets == expected, f'expected {expected}, got {targets}'
'@ | python -

$artifactDir = Join-Path $env:TEMP 'gosql-executor-linux-arm64-verification'
New-Item -ItemType Directory -Force -Path $artifactDir | Out-Null
$env:CGO_ENABLED = '0'
$env:GOOS = 'linux'
$env:GOARCH = 'arm64'
go build -o (Join-Path $artifactDir 'gosql-executor') ./cmd
go version -m (Join-Path $artifactDir 'gosql-executor')
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED -ErrorAction SilentlyContinue
go test ./...
```

Expected: all checks pass from the exact commit to be pushed.

- [ ] **Step 3: Push main to GitHub**

```powershell
git push origin main
```

Expected: `origin/main` advances to the verified workflow commit.

- [ ] **Step 4: Create and push the release tag**

```powershell
git tag -a v1.2.1 -m "Release v1.2.1"
git push origin refs/tags/v1.2.1
```

Expected: GitHub creates remote tag `v1.2.1`; the workflow's `push.tags: v*` trigger starts the release build.

- [ ] **Step 5: Poll the triggered workflow and inspect its jobs**

```powershell
$expectedSha = (git rev-parse 'v1.2.1^{}').Trim()
$runsUri = 'https://api.github.com/repos/Wooyulin/gosql-executor/actions/workflows/build.yml/runs?event=push&branch=v1.2.1&per_page=20'
$run = $null

for ($attempt = 0; $attempt -lt 50; $attempt++) {
    $runs = Invoke-RestMethod -Headers @{ Accept = 'application/vnd.github+json' } -Uri $runsUri
    $run = $runs.workflow_runs |
        Where-Object { $_.head_sha -eq $expectedSha -and $_.head_branch -eq 'v1.2.1' } |
        Select-Object -First 1

    if ($run -and $run.status -eq 'completed') {
        break
    }

    Start-Sleep -Seconds 12
}

if (-not $run) {
    throw 'GitHub Actions run for v1.2.1 was not found'
}
if ($run.status -ne 'completed') {
    throw "GitHub Actions run did not complete: $($run.html_url)"
}

$jobsUri = "https://api.github.com/repos/Wooyulin/gosql-executor/actions/runs/$($run.id)/jobs?per_page=100"
$jobs = (Invoke-RestMethod -Headers @{ Accept = 'application/vnd.github+json' } -Uri $jobsUri).jobs
$jobs | Select-Object name, status, conclusion

if ($run.conclusion -ne 'success') {
    throw "GitHub Actions run failed: $($run.html_url)"
}
if ($jobs.Count -ne 4 -or @($jobs | Where-Object conclusion -ne 'success').Count -ne 0) {
    throw "Expected four successful matrix jobs: $($run.html_url)"
}
if (@($jobs | Where-Object name -Match 'linux.*arm64|arm64.*linux').Count -ne 1) {
    throw "Linux ARM64 matrix job was not found: $($run.html_url)"
}

$run.html_url
```

Expected: workflow conclusion is `success`; every matrix job has conclusion `success`.
