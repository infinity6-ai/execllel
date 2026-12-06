#!/bin/bash -e

[ "$I6DEV_DEBUG" != "true" ] || eval "$(i6dev meta debug i6execllel-build I6DEV_DEBUG)"

export GOWORK=off

function cmd_clean() {
  local _k=""
  find -name target -o -name bin | while read _k; do
    rm -rf "$_k"
  done
}

function cmd_go() {
  go "$@"
}

function cmd_update() {
  go mod tidy
  cmd_codegen
}

function cmd_run() {
  go run . "$@"
}

function cmd_build() {
  mkdir -p bin
  go build -o bin/execllel .
}

function cmd_codegen() {
  go generate ./...
}

function cmd_test_unit() {
  go test -run '^TestUnit.*$' ./... "$@"
  [ ! -f cmd_unit_test.sh ] || ./cmd_unit_test.sh all
}

function cmd_test_web() {
  go test -run '^TestWeb.*$' ./... "$@"
}

function cmd_test_remote() {
  go test -run '^TestRemote.*$' ./... "$@"
}

function cmd_test_manual() {
  go test -run '^TestManual.*$' ./... "$@"
}

function cmd_test() {
  cmd_test_unit "$@"
  cmd_test_web "$@"
}

function cmd_fmt() {
  go fmt ./...
}

function cmd_version() {
  go run . version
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

cd "$(dirname "$0")"; _cmd="${1?"cmd is required"}"; shift; "cmd_${_cmd}" "$@"
