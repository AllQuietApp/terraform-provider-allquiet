#!/usr/bin/env python3
"""Fails when the repository downloads a build input that is not bound to content, or that is not listed.

supply-chain/download-points.toml lists every download point (.claude/rules/pinned-versions.md is the rule).
This check finds every line that fetches or installs something and every dependency manifest, and requires:

- Each line is covered by a `[[download]]` entry and each manifest by a `[[manifest]]` entry. The first entry
  that matches a line covers it.
- The line shows what its entry says: `commit` (a full commit hash), `sha256` (a checksum check next to the
  download), `manifest` (a listed manifest holds the hashes) or `version-label` (runner images only).
- A download piped into a shell always fails.
- An entry that covers nothing fails.
- Go runs with the toolchain of go.mod and never changes go.mod or go.sum on its own.
"""

import re
import subprocess
import sys
import tomllib
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent
INVENTORY = "supply-chain/download-points.toml"

SCANNED = [
    re.compile(pattern)
    for pattern in (
        r"^\.github/(workflows|actions|scripts)/",
        r"(^|/)(GNU)?[Mm]akefile$",
        r"(^|/)Dockerfile[^/]*$",
        r"^\.goreleaser\.ya?ml$",
        r"\.sh$",
        r"^\.claude/settings[^/]*\.json$",
        r"^\.mcp\.json$",
    )
]
MANIFESTS = re.compile(r"(^|/)(go\.sum|[^/]*checksums[^/]*\.sha256|\.pre-commit-config\.yaml|package-lock\.json|requirements[^/]*\.txt)$")

CANDIDATES = [
    ("action", re.compile(r"^\s*(-\s*)?uses:\s*[\"']?(?!\./)\S")),
    ("runner image", re.compile(r"^\s*runs-on\s*:")),
    ("tool version", re.compile(r"^\s*((node|python|go|java)-version(-file)?|terraform_version|version)\s*:")),
    ("download", re.compile(r"(?<![\w.-])(curl|wget)(?![\w.]|\s*=)|\bgit\s+clone\b")),
    ("package install", re.compile(r"\bapt(-get)?\s+(-\S+\s+)*install\b|\bpip3?\s+(-\S+\s+)*install\b|\bnpm\s+(ci|i|install|exec)\b|\bnpx\b|\bbrew\s+install\b")),
    ("go", re.compile(r"\bgo\s+(mod\s+(download|tidy)|get|install|run|build|test|generate)\b")),
    ("image", re.compile(r"\bdocker(\s+|-)(compose\s+(\S+\s+)*?)?(pull|run|up)\b|^\s*FROM\s+\S|^\s*image\s*[:=]")),
    ("moving version", re.compile(r"(?i)version\w*[\"']?\s*[:=]\s*[\"']?latest\b")),
    ("pipe to shell", re.compile(r"(?:\s\|\s*|\|\s+)(sudo\s+)?(ba)?sh(?=\s|$|['\"`;)])(?!\s+\S*\.sh\b)")),
]
PIPE_TO_SHELL = CANDIDATES[-1][1]
NOT_A_CANDIDATE = re.compile(r"^\s*(#|//|$|(-\s+)?name\s*:)")

EVIDENCE_WINDOW = 3
EVIDENCE = {
    "commit": (0, re.compile(r"(?<![0-9a-f])[0-9a-f]{40}(?![0-9a-f])")),
    "sha256": (EVIDENCE_WINDOW, re.compile(r"sha256sum\s+(-c|--check)")),
    "version-label": (0, re.compile(r":\s*[\"']?[a-z]+-\d+(\.\d+)?[\"']?\s*$")),
}
PINS = set(EVIDENCE) | {"manifest"}
CHECKSUM_LINE = re.compile(r"[0-9a-f]{64}  (\S+)")
SINGLE_VERSION_TOOLS = {
    "Go": re.compile(r"go[0-9.]+\.linux-amd64\.tar\.gz"),
    "golangci-lint": re.compile(r"golangci-lint-[0-9.]+-linux-amd64\.tar\.gz"),
    "GoReleaser": re.compile(r"goreleaser_[0-9.]+_Linux_x86_64\.tar\.gz"),
}
GO_SETTINGS = {"GOTOOLCHAIN": "local", "GOFLAGS": "-mod=readonly"}


def repository_files(root):
    listed = subprocess.run(["git", "-C", str(root), "ls-files", "-z"], capture_output=True, check=False)
    if listed.returncode == 0 and listed.stdout:
        return sorted(name for name in listed.stdout.decode("utf-8").split("\0") if name and (root / name).is_file())
    return sorted(
        path.relative_to(root).as_posix()
        for path in root.rglob("*")
        if path.is_file() and ".git" not in path.relative_to(root).parts
    )


def candidate_lines(root, files):
    for name in files:
        if MANIFESTS.search(name) or not any(pattern.search(name) for pattern in SCANNED):
            continue
        try:
            lines = (root / name).read_text(encoding="utf-8").splitlines()
        except UnicodeDecodeError:
            continue
        for number, line in enumerate(lines, start=1):
            if NOT_A_CANDIDATE.match(line):
                continue
            kinds = [kind for kind, pattern in CANDIDATES if pattern.search(line)]
            if kinds:
                yield name, number, line, kinds, lines


def has_evidence(entry, manifests, number, lines):
    if entry["pin"] == "manifest":
        return entry["manifest"] in manifests
    window, pattern = EVIDENCE[entry["pin"]]
    return any(pattern.search(other) for other in lines[number - 1:number + window])


def entry_problem(entry):
    for field in ("files", "pattern", "pin", "what"):
        if not entry.get(field):
            return f"`{field}` is missing"
    if entry["pin"] not in PINS:
        return f"unknown pin `{entry['pin']}`"
    if entry["pin"] == "manifest" and not entry.get("manifest"):
        return "`pin = \"manifest\"` needs `manifest`"
    return None


def check_downloads(root, files, inventory, manifests, violations):
    entries = []
    for index, entry in enumerate(inventory.get("download", []), start=1):
        problem = entry_problem(entry)
        if problem:
            violations.append(f"{INVENTORY}: download entry {index} ({entry.get('what', 'no `what`')}): {problem}")
        else:
            entries.append((entry, re.compile(entry["files"]), re.compile(entry["pattern"]), []))

    for name, number, line, kinds, lines in candidate_lines(root, files):
        where = f"{name}:{number}"
        if PIPE_TO_SHELL.search(line):
            violations.append(f"{where}: a download piped into a shell cannot be bound to content")
            continue
        covering = next((item for item in entries if item[1].search(name) and item[2].search(line)), None)
        if covering is None:
            violations.append(f"{where}: {', '.join(kinds)} is not in {INVENTORY}: `{line.strip()[:120]}`")
            continue
        entry, _, _, covered = covering
        covered.append(where)
        if not has_evidence(entry, manifests, number, lines):
            violations.append(f"{where}: listed as `{entry['pin']}` ({entry['what']}), but the line does not show it")

    for entry, _, _, covered in entries:
        if not covered:
            violations.append(f"{INVENTORY}: `{entry['what']}` covers no line any more, remove or correct it")
    return [entry for entry, _, _, _ in entries]


def go_problems(root, files):
    go_mod = (root / "go.mod").read_text(encoding="utf-8") if (root / "go.mod").is_file() else ""
    toolchain = re.search(r"^toolchain go(\d+\.\d+\.\d+)$", go_mod, re.MULTILINE)
    if not re.search(r"^go \d+\.\d+\.\d+$", go_mod, re.MULTILINE) or not toolchain:
        yield "go.mod does not name an exact `go` version and an exact `toolchain`"
        return
    for name in files:
        if MANIFESTS.search(name) and "checksums" in name:
            archives = CHECKSUM_LINE.findall((root / name).read_text(encoding="utf-8"))
            if any(SINGLE_VERSION_TOOLS["Go"].fullmatch(archive) for archive in archives) and (
                f"go{toolchain.group(1)}.linux-amd64.tar.gz" not in archives
            ):
                yield f"{name} lists another Go than the toolchain of go.mod ({toolchain.group(1)})"
    for name in files:
        if not re.search(r"^\.github/workflows/.*\.ya?ml$", name):
            continue
        text = (root / name).read_text(encoding="utf-8")
        if not re.search(r"^\s*(-\s*)?(run:\s*)?go\s+\w", text, re.MULTILINE) and "goreleaser " not in text:
            continue
        for setting, value in GO_SETTINGS.items():
            if not re.search(rf"^\s*{setting}:\s*[\"']?{re.escape(value)}[\"']?\s*$", text, re.MULTILINE):
                yield f"{name} runs Go without `{setting}: {value}`"


def manifest_problems(form, text, root, files):
    if form == "go-sum":
        if not re.search(r"^\S+ v\S+ h1:[A-Za-z0-9+/]{43}=$", text, re.MULTILINE):
            yield "holds no module hash"
        yield from go_problems(root, files)
    elif form == "sha256-list":
        archives = []
        for line in text.splitlines():
            match = CHECKSUM_LINE.fullmatch(line)
            if not match:
                yield f"`{line[:60]}` is not `<sha256>  <archive>`"
            else:
                archives.append(match.group(1))
        if len(archives) != len(set(archives)):
            yield "an archive is listed twice"
        for tool, pattern in SINGLE_VERSION_TOOLS.items():
            if sum(1 for archive in archives if pattern.fullmatch(archive)) > 1:
                yield f"more than one {tool} version is listed"
    else:
        yield f"unknown form `{form}`"


def check_manifests(root, files, inventory, violations):
    listed = set()
    for entry in inventory.get("manifest", []):
        if not entry.get("file") or not entry.get("form"):
            violations.append(f"{INVENTORY}: a manifest entry lacks `file` or `form`")
            continue
        listed.add(entry["file"])
        path = root / entry["file"]
        if not path.is_file():
            violations.append(f"{INVENTORY}: manifest {entry['file']} does not exist")
            continue
        for problem in manifest_problems(entry["form"], path.read_text(encoding="utf-8"), root, files):
            violations.append(f"{entry['file']}: {problem}")
    for name in files:
        if MANIFESTS.search(name) and name not in listed:
            violations.append(f"{name}: dependency manifest is not in {INVENTORY}")
        if name == "go.mod" and "go.sum" not in listed:
            violations.append(f"go.mod: go.sum is not listed in {INVENTORY}")
    return listed


def check(root):
    """(violations, valid entries, manifest files) for the repository at `root`."""
    violations = []
    inventory_path = root / INVENTORY
    if not inventory_path.is_file():
        return [f"{INVENTORY} does not exist"], [], set()
    try:
        inventory = tomllib.loads(inventory_path.read_text(encoding="utf-8"))
    except tomllib.TOMLDecodeError as error:
        return [f"{INVENTORY}: not valid TOML ({error})"], [], set()
    files = repository_files(root)
    manifests = check_manifests(root, files, inventory, violations)
    entries = check_downloads(root, files, inventory, manifests, violations)
    return violations, entries, manifests


def main():
    violations, entries, manifests = check(REPO_ROOT)
    if violations:
        print("download check failed:")
        print("\n".join(f"  {violation}" for violation in violations))
        return 1
    print(f"download check passed ({len(entries)} download entries, {len(manifests)} manifests)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
