#!/bin/bash -e

function cmd_version() {
  go run ./_buildllel version "$@"
}

function cmd_release_exists() {
  local _version="${1:-$(cmd_version)}"
  [ ! -z "$_version" ]
  git fetch --tags origin 2>/dev/null || git fetch --tags 2>/dev/null || true
  git rev-parse -q --verify "refs/tags/$_version" >/dev/null 2>&1 || \
    git rev-parse -q --verify "refs/tags/$_version^{commit}" >/dev/null 2>&1 || \
    git tag -l | grep -q "^$_version$" || \
    [ -n "$(git ls-remote --tags origin "refs/tags/$_version" 2>/dev/null)" ]
}

function cmd_release() {
  local _version="${1:-$(cmd_version)}"
  [ ! -z "$_version" ]
  [ -z "$(git status -s "$@")" ]
  if git rev-parse --verify '@{u}' >/dev/null 2>&1; then
    [ "x0" == "x$(git rev-list --count '@{u}..HEAD')" ]
  fi
  local _tag="$_version"
  if cmd_release_exists "$_version"; then
    echo "tag already exists: $_tag" 1>&2
    false
  else
    if [ -n "$(git status -s)" ]; then
      git add .
      git commit -m "release: $_tag"
      git push origin HEAD 2>/dev/null || git push || true
    fi
    git tag "$_tag"
    git push origin "$_tag" 2>/dev/null || git push origin "$_tag" || true
  fi
}

_cmd="${1?"cmd is required"}"; shift; "cmd_${_cmd}" "$@"
