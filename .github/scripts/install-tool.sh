#!/usr/bin/env bash
# Installs a build tool from its release archive after checking the archive
# against .github/tool-checksums.sha256.
#
#   install-tool.sh go | golangci-lint | goreleaser      the one version in the list
#   install-tool.sh terraform <version>                  a version in the list
#   install-tool.sh --verify-all                         download and check every archive
set -euo pipefail

checksums="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/tool-checksums.sha256"
downloads="${RUNNER_TEMP:?}/tool-downloads"
mkdir -p "$downloads"

url_of() {
  local archive="$1"
  if [[ "$archive" =~ ^go[0-9.]+\.linux-amd64\.tar\.gz$ ]]; then
    echo "https://go.dev/dl/${archive}"
  elif [[ "$archive" =~ ^golangci-lint-([0-9.]+)-linux-amd64\.tar\.gz$ ]]; then
    echo "https://github.com/golangci/golangci-lint/releases/download/v${BASH_REMATCH[1]}/${archive}"
  elif [[ "$archive" =~ ^goreleaser_([0-9.]+)_Linux_x86_64\.tar\.gz$ ]]; then
    echo "https://github.com/goreleaser/goreleaser/releases/download/v${BASH_REMATCH[1]}/goreleaser_Linux_x86_64.tar.gz"
  elif [[ "$archive" =~ ^terraform_([0-9A-Za-z.-]+)_linux_amd64\.zip$ ]]; then
    echo "https://releases.hashicorp.com/terraform/${BASH_REMATCH[1]}/${archive}"
  else
    echo "No download address for ${archive}" >&2
    return 1
  fi
}

fetch() {
  local archive="$1" url
  url="$(url_of "$archive")"
  curl -fsSL --retry 3 -o "${downloads}/${archive}" "$url"
  (cd "$downloads" && awk -v name="$archive" '$2 == name' "$checksums" | sha256sum -c -)
}

archive_of() {
  local tool="$1" version="${2:-}" pattern matches
  case "$tool" in
    go) pattern='^go[0-9.]+\.linux-amd64\.tar\.gz$' ;;
    golangci-lint) pattern='^golangci-lint-[0-9.]+-linux-amd64\.tar\.gz$' ;;
    goreleaser) pattern='^goreleaser_[0-9.]+_Linux_x86_64\.tar\.gz$' ;;
    terraform) [ -n "$version" ] || { echo "terraform needs a version" >&2; return 1; }
               pattern="^terraform_${version//./\\.}_linux_amd64\\.zip\$" ;;
    *) echo "Unknown tool ${tool}" >&2; return 1 ;;
  esac
  matches="$(awk '{print $2}' "$checksums" | grep -E "$pattern" || true)"
  if [ "$(printf '%s\n' "$matches" | grep -c .)" -ne 1 ]; then
    echo "${checksums} must list exactly one archive for ${tool} ${version}" >&2
    return 1
  fi
  printf '%s\n' "$matches"
}

if [ "${1:-}" = "--verify-all" ]; then
  while read -r _ archive; do
    fetch "$archive"
  done < "$checksums"
  exit 0
fi

tool="${1:?tool name}"
archive="$(archive_of "$tool" "${2:-}")"
fetch "$archive"

target="${RUNNER_TEMP}/tools/${tool}"
rm -rf "$target"
mkdir -p "$target"
case "$tool" in
  go)
    tar -xzf "${downloads}/${archive}" -C "$target" --strip-components=1
    echo "${target}/bin" >> "$GITHUB_PATH"
    "${target}/bin/go" version
    ;;
  golangci-lint)
    tar -xzf "${downloads}/${archive}" -C "$target" --strip-components=1
    echo "$target" >> "$GITHUB_PATH"
    "${target}/golangci-lint" version
    ;;
  goreleaser)
    tar -xzf "${downloads}/${archive}" -C "$target" goreleaser
    echo "$target" >> "$GITHUB_PATH"
    "${target}/goreleaser" --version
    ;;
  terraform)
    unzip -q -o "${downloads}/${archive}" terraform -d "$target"
    echo "$target" >> "$GITHUB_PATH"
    "${target}/terraform" version
    ;;
esac
