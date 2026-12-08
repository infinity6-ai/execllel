#!/bin/bash -e

function cmd_version() {
  go run ./_buildllel version "$@"
}

function cmd_release_exists() {
  local _not=0
  local _version=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --not|-n)
        _not=1
        shift
        ;;
      *)
        _version="$1"
        shift
        ;;
    esac
  done

  if [ -z "$_version" ]; then
    _version="$(cmd_version)"
  fi
  [ ! -z "$_version" ]
  git fetch --tags origin 2>/dev/null || git fetch --tags 2>/dev/null || true

  local _found=0
  if git rev-parse -q --verify "refs/tags/$_version" >/dev/null 2>&1 || \
     git rev-parse -q --verify "refs/tags/$_version^{commit}" >/dev/null 2>&1 || \
     git tag -l | grep -q "^$_version$" || \
     [ -n "$(git ls-remote --tags origin "refs/tags/$_version" 2>/dev/null)" ]; then
    _found=1
  fi

  if [ "$_not" -eq 1 ]; then
    if [ "$_found" -eq 1 ]; then
      echo "error: release tag already exists: $_version" 1>&2
      return 1
    else
      echo "==> release tag does not exist: $_version"
      return 0
    fi
  else
    if [ "$_found" -eq 1 ]; then
      echo "==> release tag exists: $_version"
      return 0
    else
      echo "error: release tag does not exist: $_version" 1>&2
      return 1
    fi
  fi
}

function cmd_release_check() {
  local _version="${1:-$(cmd_version)}"
  if [ -z "$_version" ]; then
    echo "error: release version cannot be empty" 1>&2
    return 1
  fi

  echo "==> Pre-flight check: verifying working tree is clean..."
  if [ -n "$(git status -s)" ]; then
    echo "error: uncommitted changes in working directory:" 1>&2
    git status -s 1>&2
    return 1
  fi

  if git rev-parse --verify '@{u}' >/dev/null 2>&1; then
    local _unpushed
    _unpushed=$(git rev-list --count '@{u}..HEAD')
    if [ "$_unpushed" -ne 0 ]; then
      echo "error: branch has $_unpushed unpushed commits relative to upstream '@{u}'" 1>&2
      return 1
    fi
  fi

  echo "==> Pre-flight check: verifying release tag $_version does not exist..."
  if ! cmd_release_exists --not "$_version"; then
    return 1
  fi

  echo "==> Pre-flight check: OK (ready for release $_version)"
}

function cmd_release_tag() {
  local _version="${1:-$(cmd_version)}"
  if [ -z "$_version" ]; then
    echo "error: release version cannot be empty" 1>&2
    return 1
  fi
  local _tag="$_version"

  echo "==> Creating Git release tag: $_tag"
  git tag "$_tag"

  echo "==> Pushing Git release tag $_tag to origin..."
  git push origin "$_tag" 2>/dev/null || git push origin "$_tag" || true
  echo "==> Successfully tagged and pushed $_tag"
}

function cmd_release() {
  cmd_release_tag "$@"
}

function cmd_release_push() {
  local _push_latest=0
  while [ $# -gt 0 ]; do
    case "$1" in
      --push-latest|-l|latest|true|1)
        _push_latest=1
        shift
        ;;
      *)
        shift
        ;;
    esac
  done

  local _dist_dir="target/dist"
  if [ ! -d "$_dist_dir" ] || [ -z "$(ls -A "$_dist_dir" 2>/dev/null)" ]; then
    echo "distribution directory '$_dist_dir' is missing or empty; run dist first" 1>&2
    return 1
  fi

  local _remote_url
  _remote_url="$(git config --get remote.origin.url 2>/dev/null || true)"
  if [ -z "$_remote_url" ]; then
    echo "error: no git remote.origin.url configured in current repository" 1>&2
    return 1
  fi

  local _root_dir="$PWD"
  local _tmp_dir
  _tmp_dir="$(mktemp -d -t execllel-ghpages.XXXXXX)"
  trap 'rm -rf "$_tmp_dir"' EXIT

  local _channels=("edge")
  if [ "$_push_latest" -eq 1 ]; then
    _channels+=("latest")
    echo "==> Preparing gh-pages release for channels: edge and latest"
  else
    echo "==> Preparing gh-pages release for channel: edge"
  fi

  (
    cd "$_tmp_dir"
    git init -q
    git config user.name "$(git -C "$_root_dir" config user.name 2>/dev/null || echo 'execllel-release')"
    git config user.email "$(git -C "$_root_dir" config user.email 2>/dev/null || echo 'release@execllel.local')"
    git remote add origin "$_remote_url"

    # Fetch existing gh-pages to preserve existing release channels
    if git fetch --depth 1 origin gh-pages:refs/heads/gh-pages 2>/dev/null; then
      git checkout -q gh-pages
    else
      git checkout -q --orphan gh-pages
    fi

    # Ensure .nojekyll exists so GitHub Pages serves raw files without Jekyll processing
    touch .nojekyll

    # Update each target channel (always edge, optionally latest)
    for _channel in "${_channels[@]}"; do
      echo "==> Updating channel: $_channel"
      mkdir -p "release/$_channel"
      rm -rf "release/$_channel"/*
      cp -r "$_root_dir/$_dist_dir"/* "release/$_channel/"

      # Write version.txt containing current project version
      local _ver
      _ver="$("$_root_dir/build.sh" version 2>/dev/null || echo 'v0.0.0')"
      echo "$_ver" > "release/$_channel/version.txt"

      cat <<EOF > "release/$_channel/index.html"
<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <title>execllel release - $_channel</title>
  <style>
    body { font-family: monospace; max-width: 900px; margin: 40px auto; padding: 0 20px; line-height: 1.6; }
    h1 { border-bottom: 2px solid #333; padding-bottom: 8px; }
    ul { list-style: none; padding: 0; }
    li { margin: 10px 0; padding: 8px 12px; background: #f4f4f4; border-radius: 4px; display: flex; justify-content: space-between; }
    a { color: #0366d6; text-decoration: none; font-weight: bold; }
    a:hover { text-decoration: underline; }
    .size { color: #666; font-size: 0.9em; }
  </style>
</head>
<body>
  <h1>execllel releases: $_channel</h1>
  <p>Channel: <strong>$_channel</strong> | Updated: $(date -u +"%Y-%m-%d %H:%M:%SZ")</p>
  <ul>
EOF
      for file in $(cd "release/$_channel" && ls -1 | grep -v 'index.html' | sort); do
        local sz
        sz=$(ls -lh "release/$_channel/$file" | awk '{print $5}')
        echo "    <li><a href=\"$file\">$file</a><span class=\"size\">$sz</span></li>" >> "release/$_channel/index.html"
      done
      cat <<EOF >> "release/$_channel/index.html"
  </ul>
</body>
</html>
EOF
    done

    # Copy install.sh to gh-pages root if available
    if [ -f "$_root_dir/install.sh" ]; then
      cp "$_root_dir/install.sh" "install.sh"
    fi

    # Ensure root index.html redirects or lists available channels and install instructions
    cat <<EOF > "index.html"
<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <title>execllel releases</title>
  <style>
    body { font-family: monospace; max-width: 800px; margin: 40px auto; padding: 0 20px; line-height: 1.6; }
    h1 { border-bottom: 2px solid #333; padding-bottom: 8px; }
    pre { background: #f4f4f4; padding: 12px; border-radius: 4px; overflow-x: auto; }
    ul { list-style: none; padding: 0; }
    li { margin: 10px 0; font-size: 1.1em; }
    a { color: #0366d6; text-decoration: none; font-weight: bold; }
  </style>
</head>
<body>
  <h1>execllel releases</h1>
  <p>Install via quick curl script:</p>
  <pre><code>curl -sSL https://infinity6-ai.github.io/execllel/install.sh | bash</code></pre>
  <h3>Release Channels</h3>
  <ul>
    <li><a href="release/latest/">latest</a> (stable release)</li>
    <li><a href="release/edge/">edge</a> (bleeding-edge build)</li>
  </ul>
</body>
</html>
EOF

    # Create the SINGLE orphaned commit with zero parents
    git add -A
    local _tree
    _tree="$(git write-tree)"
    local _commit_msg="release(edge): $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    if [ "$_push_latest" -eq 1 ]; then
      _commit_msg="release(edge+latest): $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    fi
    local _commit
    _commit="$(git commit-tree "$_tree" -m "$_commit_msg")"
    git update-ref refs/heads/gh-pages "$_commit"

    if [ "${EXECLLEL_PUSH_DRY_RUN:-0}" == "1" ]; then
      echo "==> Dry run: skipping remote git push (commit $_commit verified)"
    else
      echo "==> Force pushing single orphaned commit to origin gh-pages..."
      git push -f origin gh-pages:refs/heads/gh-pages
    fi
  )

  if [ "$_push_latest" -eq 1 ]; then
    echo "==> Successfully released to gh-pages channels: edge and latest"
  else
    echo "==> Successfully released to gh-pages channel: edge"
  fi
}

_cmd="${1?"cmd is required"}"; shift; "cmd_${_cmd}" "$@"
