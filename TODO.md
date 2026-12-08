# TODO: Eliminate `_build/internal/cmds.sh` & Full Go-Native Build

## Objective
Completely remove `_build/internal/cmds.sh` and make the entire build system 100% Go-native and cross-platform (Linux, macOS, Windows) without external shell dependencies (`bash`, MSYS2).

---

## Migration Tasks

### 1. Migrate `release-exists` to Pure Go
- [ ] Implement `releaseExists(r *execllel.Runner, ver string, notExists bool) error` in `_build/main.go` (or `shs/shgit`).
- [ ] Check local tag existence using `git rev-parse -q --verify refs/tags/<ver>`.
- [ ] Check remote tag existence using `git ls-remote --tags origin refs/tags/<ver>`.
- [ ] Invert exit criteria cleanly when `--not` flag is passed.
- [ ] Replace `bash _build/internal/cmds.sh release_exists` in `release-exists` pipe.

### 2. Migrate `release-check` to Pure Go
- [ ] Implement pre-flight checks directly in Go:
  - Working tree cleanliness: `git status --porcelain` (fail if uncommitted changes).
  - Upstream sync: `git rev-list --count @{u}..HEAD` (fail if unpushed commits relative to upstream tracking branch).
  - Tag absence: invoke `releaseExists` with `notExists=true` for the current version.
- [ ] Replace `bash _build/internal/cmds.sh release_check` in `release-check` pipe.

### 3. Migrate `release-tag` to Pure Go
- [ ] Implement tag creation and push directly using `r.Cmd`:
  - `r.Cmd("id:tag-create", "git", "tag", ver).MustWait()`
  - `r.Cmd("id:tag-push", "git", "push", "origin", ver).MustWait()`
- [ ] Replace `bash _build/internal/cmds.sh release_tag` in `release-tag` pipe.

### 4. Migrate `release-push` (GitHub Pages Publisher) to Go
- [ ] Create `_build/internal/ghpages/ghpages.go`:
  - Discover `remote.origin.url` via `git config --get remote.origin.url`.
  - Create temporary workspace with `os.MkdirTemp`.
  - Initialize isolated Git repository, configure author/email, add origin remote.
  - Fetch existing `gh-pages` branch (or create orphan `gh-pages` branch if first run).
  - Write `.nojekyll` to prevent Jekyll processing on GitHub Pages.
  - Copy `target/dist/*` into `release/edge/` and optionally `release/latest/`.
  - Write `version.txt` containing project version in each release channel directory.
  - Generate clean HTML directory index for each channel listing download files and sizes.
  - Copy `install.sh` to the root of `gh-pages`.
  - Generate root `index.html` with install instructions and channel links.
  - Create single orphaned commit with zero parents: `git write-tree` + `git commit-tree` + `git update-ref`.
  - Force-push commit to `origin gh-pages:refs/heads/gh-pages` (respect `EXECLLEL_PUSH_DRY_RUN`).
- [ ] Replace `bash _build/internal/cmds.sh release_push` in `release-push` and `release-do` pipes.

### 5. Remove `_build/internal/cmds.sh`
- [ ] Delete `_build/internal/cmds.sh`.
- [ ] Verify that no remaining references to `cmds.sh` exist in `_build/main.go`, `BUILD_HOWTO.md`, or scripts.

### 6. Validation & Verification
- [ ] Run `./build.sh --help` and `./build.sh release --help`.
- [ ] Run `./build.sh release exists` and `./build.sh release exists --not`.
- [ ] Run `./build.sh release check`.
- [ ] Run `./build.sh --show-cmds verify`.
- [ ] Run `./build.sh --show-cmds -j 1 verify`.
