#!/bin/bash -e

[ "$I6DEV_DEBUG" != "true" ] || if i6dev meta version 1>/dev/null 2>&1; then eval "$(i6dev meta debug i6execllel-build I6DEV_DEBUG)"; else set -x; fi

cd "$(dirname "$0")"

function cmd_release_exists() {
  local _version="${1:-$(go run ./buildllel version)}"
  [ ! -z "$_version" ]
  git fetch --tags origin 2>/dev/null || git fetch --tags 2>/dev/null || true
  git rev-parse -q --verify "refs/tags/$_version" >/dev/null 2>&1 || \
    git rev-parse -q --verify "refs/tags/$_version^{commit}" >/dev/null 2>&1 || \
    git tag -l | grep -q "^$_version$" || \
    [ -n "$(git ls-remote --tags origin "refs/tags/$_version" 2>/dev/null)" ]
}

function cmd_release() {
  local _version="${1:-$(go run ./buildllel version)}"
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

case "$1" in
  release)
    shift
    cmd_release "$@"
    ;;
  release_exists)
    shift
    cmd_release_exists "$@"
    ;;
  *)
    exec go run ./buildllel "$@"
    ;;
esac
