import pathlib
import shutil
import tempfile
import textwrap
import unittest

import supply_chain_check as check

COMMIT = "a5ac7e51b41094c92402da3b24376905380afc29"
SHA = "a" * 64
WORKFLOW = ".github/workflows/test.yml"
SCRIPT = ".github/scripts/install-tool.sh"
CHECKSUMS = ".github/tool-checksums.sha256"
GO_MOD = "module example.org/provider\n\ngo 1.22.7\n\ntoolchain go1.23.3\n"
GO_SUM = "example.org/module v1.0.0 h1:" + "A" * 43 + "=\n"
GO_ENV = "env:\n  GOTOOLCHAIN: local\n  GOFLAGS: -mod=readonly\n"


def entry(what, files, pattern, pin, extra=""):
    return f"""
    [[download]]
    what = "{what}"
    files = '{files}'
    pattern = '{pattern}'
    pin = "{pin}"
    {extra}
"""


def manifest(file, form):
    return f'[[manifest]]\nfile = "{file}"\nform = "{form}"\n'


ACTIONS = entry("actions", r"^\.github/", "uses:", "commit")
TOOLS = entry("tools", r"\.sh$", "curl ", "sha256")
MODULES = manifest("go.sum", "go-sum") + entry("modules", r"^\.github/", r"\bgo\s", "manifest", 'manifest = "go.sum"')
GO_FILES = {"go.mod": GO_MOD, "go.sum": GO_SUM}


class RepositoryTest(unittest.TestCase):
    def violations(self, inventory, files):
        with tempfile.TemporaryDirectory() as directory:
            root = pathlib.Path(directory)
            for name, content in {check.INVENTORY: inventory, **files}.items():
                (root / name).parent.mkdir(parents=True, exist_ok=True)
                (root / name).write_text(textwrap.dedent(content), encoding="utf-8")
            return check.check(root)[0]

    def assert_fails(self, inventory, files, expected):
        violations = self.violations(inventory, files)
        self.assertEqual(len(violations), 1, violations)
        self.assertIn(expected, violations[0])

    def assert_passes(self, inventory, files):
        self.assertEqual(self.violations(inventory, files), [])


class DownloadTest(RepositoryTest):
    def test_action_by_commit_passes_and_by_tag_fails(self):
        self.assert_passes(ACTIONS, {WORKFLOW: f"steps:\n  - uses: actions/checkout@{COMMIT} # v4.1.6\n"})
        self.assert_fails(ACTIONS, {WORKFLOW: "steps:\n  - uses: actions/checkout@v4\n"}, "listed as `commit`")

    def test_runner_image_needs_a_version_label(self):
        inventory = entry("runner", r"^\.github/", "runs-on", "version-label")
        self.assert_passes(inventory, {WORKFLOW: "jobs:\n  a:\n    runs-on: ubuntu-24.04\n"})
        self.assert_fails(inventory, {WORKFLOW: "jobs:\n  a:\n    runs-on: ubuntu-latest\n"}, "version-label")

    def test_a_tool_fetched_by_version_is_not_listed(self):
        for line in ('go-version: "1.23.3"', "go-version-file: go.mod", "terraform_version: 1.4.7", "version: v1.64.8"):
            with self.subTest(line):
                self.assert_fails("", {WORKFLOW: f"with:\n  {line}\n"}, "tool version is not in")

    def test_download_needs_a_checksum_check_next_to_it(self):
        checked = 'curl -fsSL -o "$archive" "$url"\nsha256sum -c sums\n'
        self.assert_passes(TOOLS, {SCRIPT: checked})
        self.assert_fails(TOOLS, {SCRIPT: 'curl -fsSL -o "$archive" "$url"\ntar -xzf "$archive"\n'}, "listed as `sha256`")

    def test_download_piped_into_a_shell_always_fails(self):
        self.assert_fails(TOOLS, {SCRIPT: "curl -s https://example.org/install.sh | sh\ncurl -o tool https://example.org/tool\nsha256sum -c sums\n"}, "piped into a shell")

    def test_unlisted_download_points_fail(self):
        cases = {
            "download is not in": {"build.sh": "wget -O /tmp/tool https://example.org/tool\n"},
            "go is not in": {WORKFLOW: GO_ENV + "steps:\n  - run: go install example.org/tool@latest\n", **GO_FILES},
            "package install is not in": {WORKFLOW: "steps:\n  - run: sudo apt-get install -y jq\n"},
            "image is not in": {WORKFLOW: "steps:\n  - run: docker run alpine:3 true\n"},
        }
        for expected, files in cases.items():
            with self.subTest(expected):
                self.assert_fails(manifest("go.sum", "go-sum") if "go.mod" in files else "", files, expected)

    def test_names_and_comments_are_not_download_points(self):
        self.assert_passes("", {WORKFLOW: "steps:\n  - name: Run go build with curl\n    run: echo done\n  # go install nothing\n"})

    def test_entry_that_covers_nothing_fails(self):
        self.assert_fails(ACTIONS, {}, "covers no line any more")


class ManifestTest(RepositoryTest):
    def test_unlisted_manifest_fails(self):
        self.assert_fails("", {CHECKSUMS: f"{SHA}  go1.23.3.linux-amd64.tar.gz\n"}, "dependency manifest is not in")
        violations = self.violations("", GO_FILES)
        self.assertEqual(len(violations), 2, violations)

    def test_go_runs_with_the_toolchain_of_go_mod_and_read_only_modules(self):
        workflow = GO_ENV + "steps:\n  - run: go build .\n"
        self.assert_passes(MODULES, {**GO_FILES, WORKFLOW: workflow})
        for setting in ("GOTOOLCHAIN: local", "GOFLAGS: -mod=readonly"):
            with self.subTest(setting):
                weakened = workflow.replace(f"  {setting}\n", "")
                self.assert_fails(MODULES, {**GO_FILES, WORKFLOW: weakened}, f"runs Go without `{setting}`")
        self.assert_fails(MODULES, {**GO_FILES, WORKFLOW: workflow, "go.mod": "module m\n\ngo 1.22\n"}, "exact `toolchain`")
        self.assert_fails(MODULES, {**GO_FILES, WORKFLOW: workflow, "go.sum": "\n"}, "holds no module hash")

    def test_checksum_list_holds_the_go_of_go_mod_and_one_version_per_tool(self):
        inventory = MODULES.replace(entry("modules", r"^\.github/", r"\bgo\s", "manifest", 'manifest = "go.sum"'), "") + manifest(CHECKSUMS, "sha256-list")
        good = f"{SHA}  go1.23.3.linux-amd64.tar.gz\n{SHA}  terraform_1.0.11_linux_amd64.zip\n{SHA}  terraform_1.4.7_linux_amd64.zip\n"
        self.assert_passes(inventory, {**GO_FILES, CHECKSUMS: good})
        self.assert_fails(inventory, {**GO_FILES, CHECKSUMS: good.replace("go1.23.3", "go1.23.4")}, "another Go than the toolchain")
        self.assert_fails(inventory, {**GO_FILES, CHECKSUMS: good + f"{SHA}  goreleaser_1.26.2_Linux_x86_64.tar.gz\n{SHA}  goreleaser_1.26.3_Linux_x86_64.tar.gz\n"}, "more than one GoReleaser")
        self.assert_fails(inventory, {**GO_FILES, CHECKSUMS: good + "terraform_1.5.0_linux_amd64.zip\n"}, "is not `<sha256>  <archive>`")


class ThisRepositoryTest(unittest.TestCase):
    """Runs the check on a copy of this repository, as it is and with one pin weakened at a time."""

    def violations(self, file=None, old=None, new=None):
        with tempfile.TemporaryDirectory() as directory:
            copy = pathlib.Path(directory)
            for name in check.repository_files(check.REPO_ROOT):
                (copy / name).parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(check.REPO_ROOT / name, copy / name)
            if file and new is None:
                (copy / file).unlink()
            elif file:
                text = (copy / file).read_text(encoding="utf-8")
                self.assertIn(old, text, f"{file} no longer holds the line this test weakens")
                (copy / file).write_text(text.replace(old, new), encoding="utf-8")
            return " | ".join(check.check(copy)[0])

    def test_this_repository_passes(self):
        self.assertEqual("", self.violations())

    def test_each_weakened_pin_is_reported(self):
        release = ".github/workflows/release.yml"
        cases = [
            ("listed as `commit`", release, "crazy-max/ghaction-import-gpg@01dd5d3ca463c7f10f7f4f7b4f177225ac661ee4", "crazy-max/ghaction-import-gpg@v6"),
            ("version-label", release, "runs-on: ubuntu-24.04", "runs-on: ubuntu-latest"),
            ("tool version is not in", release, "run: .github/scripts/install-tool.sh go\n", "uses: actions/setup-go@cdcb36043654635271a94b9a6d1392de5bb323a7\n        with:\n          go-version-file: go.mod\n"),
            ("listed as `sha256`", SCRIPT, "| sha256sum -c -)", ")"),
            ("piped into a shell", WORKFLOW, "run: .github/scripts/install-tool.sh golangci-lint", "run: curl -sSfL https://example.org/install.sh | sh -s -- -b bin v1.64.8"),
            ("runs Go without `GOTOOLCHAIN: local`", release, "  GOTOOLCHAIN: local\n", ""),
            ("runs Go without `GOFLAGS: -mod=readonly`", WORKFLOW, "  GOFLAGS: -mod=readonly\n", ""),
            ("another Go than the toolchain", "go.mod", "toolchain go1.23.3", "toolchain go1.23.4"),
            ("is not `<sha256>  <archive>`", CHECKSUMS, "  terraform_1.4.7_linux_amd64.zip", " terraform_1.4.7_linux_amd64.zip"),
            ("does not exist", "go.sum", None, None),
            ("go is not in", WORKFLOW, "      - run: go build -v .\n", "      - run: go install example.org/tool@latest\n"),
        ]
        for expected, file, old, new in cases:
            with self.subTest(expected=expected, file=file):
                self.assertIn(expected, self.violations(file, old, new))


if __name__ == "__main__":
    unittest.main()
