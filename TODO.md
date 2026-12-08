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
- [x] Implement Git pre-flight checks directly in Go (`shs/shsgit/` virtual procs):
  - **Working Tree Cleanliness**: `PorcelainCheck` (`shs/git/porcelain-check.llel`).
  - **Upstream Sync**: `UpstreamCheck` (`shs/git/upstream-check.llel`).
  - **Tag Absence**: `TagExists` (`shs/git/tag-exists.llel` with `--not`).
- [x] Add unit tests in `shs/shsgit/` covering clean, dirty, unpushed, and un-tracked scenarios using `testify/require`.
- [x] Replace `bash _build/internal/cmds.sh release_check` in `release-check` pipe in `_build/main.go`.

### 3. Migrate `release-tag` to Pure Go
- [x] Implement tag creation and push directly using `r.Cmd`:
  - `r.Cmd("id:tag-create", "git", "tag", ver).MustWait()`
  - Respect `EXECLLEL_PUSH_DRY_RUN`: skip remote push `r.Cmd("id:tag-push", "git", "push", "origin", ver)` if dry run is active.
- [x] Replace `bash _build/internal/cmds.sh release_tag` in `release-tag` pipe in `_build/main.go`.

### 4. Migrate `release-push` (GitHub Pages Publisher) to Go
- [x] Create `_build/internal/ghpages/` following the modular <100 LOC rule:
  - `ghpages.go`: Publisher options and entry point `Publish(opts Options) error`.
  - `ghpages_git.go`: Git repository setup, orphan checkout, zero-parent commit, and force-push.
  - `ghpages_html.go`: Pure Go HTML generation and human-readable file size formatter.
  - `ghpages_channel.go`: Release channel directory preparation, asset copying, version.txt, and .nojekyll.
  - `ghpages_unit_test.go`: Automated tests for file size formatting, HTML generation, and dry-run publishing.
- [x] Integrate into `_build/main.go`:
  - Created `ghpagesProc` (`ghpages.llel`) with pflag.
  - Replaced `bash _build/internal/cmds.sh release_push` in `release-push` and `release-do` pipes.

### 5. Remove `_build/internal/cmds.sh` & Documentation Cleanup
- [x] Delete `_build/internal/cmds.sh`.
- [x] Remove `cmds.sh` line from `BUILD_HOWTO.md`.
- [x] Verify no lingering references to `cmds.sh` across the codebase using `grep_search`.

### 6. Validation & Verification
- [x] Run full test suite:
  ```bash
  go test -run '^TestUnit.*$' ./... ./_build/internal/...
  ```
- [x] Run repository verification:
  ```bash
  ./build.sh --show-cmds verify
  ./build.sh --show-cmds -j 1 verify
  ```
- [x] Validate release commands:
  ```bash
  ./build.sh release exists
  ./build.sh release exists --not
  ./build.sh release check
  ```
- [x] Validate GitHub Pages publisher in dry-run mode:
  ```bash
  EXECLLEL_PUSH_DRY_RUN=1 ./build.sh release push
  EXECLLEL_PUSH_DRY_RUN=1 ./build.sh release push --push-latest
  ```
