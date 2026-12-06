#!/usr/bin/env bash
# Print the release version: the tag without its leading "v" (v0.1.0 -> 0.1.0)
# on a tag build, otherwise dev-<shortsha>. Uses the GitHub Actions variables
# when set and falls back to git, so it also works locally.
set -euo pipefail

if [ "${GITHUB_REF_TYPE:-}" = tag ]; then
	echo "${GITHUB_REF_NAME#v}"
	exit 0
fi
sha="${GITHUB_SHA:-$(git rev-parse HEAD)}"
echo "dev-${sha:0:7}"
