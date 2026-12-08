# TODO: Eliminate `_build/internal/cmds.sh` & Full Go-Native Build

## Objective
Completely remove `_build/internal/cmds.sh` and make the entire build system 100% Go-native and cross-platform (Linux, macOS, Windows) without external shell dependencies (`bash`, MSYS2).

---

## Architectural & Engineering Guidelines

Per `GEMINI.md`:
- **Directory and Package Alignment**: Every directory matches its package declaration (`package ghpages` for `_build/internal/ghpages`, etc.).
- **File Sizing & Modularity (< 100 LOC rule)**: Avoid monolithic "bags of stuff" files. Split into clean, single-concern `[module]_[feature].go` files.
- **Virtual Procs (`procs.Proc`)**: Use minimalist zero-parameter `Run func() error` procs inspecting `os.Args[1:]` or flags where appropriate.
- **Testing Standard**: All tests in `*_unit_test.go`, using `github.com/stretchr/testify/require` and the Explicit Scenario Sub-Test pattern (`Test[Type][Scenario]`).
- **Cross-Platform Purity**: Do not rely on Unix binaries (`bash`, `awk`, `ls`, `grep`, `mktemp`). Use standard Go packages (`os`, `path/filepath`, `io`, `html/template`).

---

## Migration Tasks

### 1. Migrate `release-exists` to Pure Go
- [x] Implement `TagExists` virtual proc in `shs/shsgit/shsgit_tag_exists.go`.
- [x] Check local tag existence using `git rev-parse -q --verify refs/tags/<ver>`.
- [x] Check remote tag existence using `git ls-remote --tags origin refs/tags/<ver>`.
- [x] Invert exit criteria cleanly when `--not` flag is passed.
- [x] Replace `bash _build/internal/cmds.sh release_exists` in `release-exists` pipe in `_build/main.go`.

### 2. Migrate `release-check` to Pure Go
- [ ] Implement Git pre-flight checks directly in Go (`shs/shsgit/` or virtual proc):
  - **Working Tree Cleanliness**:
    - Inspect output of `git status --porcelain`.
    - *Note*: Git returns exit code 0 even when dirty. Must capture output, check if non-empty, and report uncommitted changes to stderr before failing.
  - **Upstream Sync**:
    - First check if upstream tracking branch exists via `git rev-parse --verify @{u}` (to prevent fatal errors on unattached branches).
    - If tracking branch exists, inspect `git rev-list --count @{u}..HEAD`.
    - Parse integer count; fail if count > 0 with descriptive error message.
  - **Tag Absence**:
    - Invoke `shsgit.TagExists` (or its underlying logic) with `--not` for the current version.
- [ ] Add unit tests in `shs/shsgit/` for pre-flight check logic covering clean, dirty, unpushed, and un-tracked scenarios using `testify/require`.
- [ ] Replace `bash _build/internal/cmds.sh release_check` in `release-check` pipe in `_build/main.go`.

### 3. Migrate `release-tag` to Pure Go
- [ ] Implement tag creation and push directly using `r.Cmd`:
  - `r.Cmd("id:tag-create", "git", "tag", ver).MustWait()`
  - Respect `EXECLLEL_PUSH_DRY_RUN`: skip remote push `r.Cmd("id:tag-push", "git", "push", "origin", ver)` if dry run is active.
- [ ] Replace `bash _build/internal/cmds.sh release_tag` in `release-tag` pipe in `_build/main.go`.

### 4. Migrate `release-push` (GitHub Pages Publisher) to Go
- [ ] Create `_build/internal/ghpages/` following the modular <100 LOC rule:
  - `ghpages.go`:
    - Publisher options struct (`DistDir`, `RemoteURL`, `Channels`, `Version`, `DryRun`).
    - Main entry point `Publish(opts Options) error`.
    - Validation that `target/dist` exists and contains release artifacts.
  - `ghpages_git.go`:
    - Workspace isolation via `os.MkdirTemp`.
    - Git initialization and origin remote configuration.
    - User/email identity configuration: read current git config or fall back to `execllel-release` / `release@execllel.local` so `git commit-tree` succeeds in headless/CI environments.
    - Fetch existing `gh-pages` branch (`git fetch --depth 1 origin gh-pages:refs/heads/gh-pages`) to preserve existing channels (e.g. keeping `release/latest/` when publishing `release/edge/`), falling back to orphan branch creation on first run.
    - Single orphaned commit creation with zero parents: `git write-tree` + `git commit-tree` + `git update-ref refs/heads/gh-pages`.
    - Force-push to `origin gh-pages:refs/heads/gh-pages` (respecting `EXECLLEL_PUSH_DRY_RUN`).
  - `ghpages_html.go`:
    - Directory indexing and file copying (`target/dist/*` into `release/<channel>/`).
    - Generation of `release/<channel>/version.txt` and root/channel `index.html`.
    - Pure Go human-readable file size formatter (`os.FileInfo.Size()` -> B, KB, MB) eliminating shell dependencies (`ls`, `awk`).
    - Copy `install.sh` to root and ensure `.nojekyll` exists.
  - `ghpages_unit_test.go`:
    - Unit tests covering HTML generation, channel isolation, size formatting, and directory structure.
- [ ] Integrate into `_build/main.go`:
  - Create a virtual proc or direct invocation for `ghpages.Publish`.
  - Replace `bash _build/internal/cmds.sh release_push` in `release-push` and `release-do` pipes.

### 5. Remove `_build/internal/cmds.sh` & Documentation Cleanup
- [ ] Delete `_build/internal/cmds.sh`.
- [ ] Remove `cmds.sh` line from `BUILD_HOWTO.md`.
- [ ] Verify no lingering references to `cmds.sh` across the codebase using `grep_search`.

### 6. Validation & Verification
- [ ] Run full test suite:
  ```bash
  go test -run '^TestUnit.*$' ./... ./_build/internal/...
  ```
- [ ] Run repository verification:
  ```bash
  ./build.sh --show-cmds verify
  ./build.sh --show-cmds -j 1 verify
  ```
- [ ] Validate release commands:
  ```bash
  ./build.sh release exists
  ./build.sh release exists --not
  ./build.sh release check
  ```
- [ ] Validate GitHub Pages publisher in dry-run mode:
  ```bash
  EXECLLEL_PUSH_DRY_RUN=1 ./build.sh release push
  EXECLLEL_PUSH_DRY_RUN=1 ./build.sh release push --push-latest
  ```
