#!/bin/bash -e

cd "$(dirname "$0")"
exec go run ./_buildllel "$@"
