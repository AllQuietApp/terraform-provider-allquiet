import pathlib
import shutil
import tempfile
import textwrap
import unittest

import supply_chain_check as check

COMMIT = "a5ac7e51b41094c92402da3b24376905380afc29"
WORKFLOW = ".github/workflows/test.yml"
GO_MOD = "module example.org/provider\n\ngo 1.22.7\n\ntoolchain go1.23.3\n"
GO_SUM = "example.org/module v1.0.0 h1:" + "A" * 43 + "=\n"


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
TOOLS = entry("tools", r"^\.github/", r"(go-version-file|terraform_version|version)\s*:", "exact-version")
DOWNLOADS = entry("downloads", r"\.sh$", "curl ", "sha256")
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

    def test_a_build_tool_is_one_exact_version(self):
        for line in ("go-version-file: 'go.mod'", "terraform_version: '1.4.7'", "terraform_version: 1.8.0-alpha20240216", "version: v1.64.8"):
            with self.subTest(line):
                self.assert_passes(TOOLS, {WORKFLOW: f"with:\n  {line}\n"})
                self.assert_fails("", {WORKFLOW: f"with:\n  {line}\n"}, "tool version is not in")
        for line in ("version: latest", "version: '~> v1'", "terraform_version: '1.4.*'", "terraform_version: 1.4", "go-version: stable"):
            with self.subTest(line):
                violations = self.violations(TOOLS + entry("go", r"^\.github/", "go-version:", "exact-version"), {WORKFLOW: f"with:\n  {line}\n  go-version: 1.23.3\n"})
                self.assertTrue(any("listed as `exact-version`" in violation for violation in violations), violations)

    def test_a_matrix_of_tool_versions_holds_exact_versions_only(self):
        workflow = "matrix:\n  terraform:\n    - '1.0.11' # a comment\n    - '1.4.7'\nsteps:\n  - with:\n      terraform_version: ${{ matrix.terraform }}\n"
        self.assert_passes(TOOLS, {WORKFLOW: workflow})
        self.assert_fails(TOOLS, {WORKFLOW: workflow.replace("'1.4.7'", "'1.4.*'")}, "listed as `exact-version`")

    def test_download_needs_a_checksum_check_next_to_it(self):
        checked = 'curl -fsSL -o "$archive" "$url"\nsha256sum -c sums\n'
        self.assert_passes(DOWNLOADS, {"build.sh": checked})
        self.assert_fails(DOWNLOADS, {"build.sh": 'curl -fsSL -o "$archive" "$url"\ntar -xzf "$archive"\n'}, "listed as `sha256`")

    def test_download_piped_into_a_shell_always_fails(self):
        self.assert_fails(DOWNLOADS, {"build.sh": "curl -s https://example.org/install.sh | sh\ncurl -o tool https://example.org/tool\nsha256sum -c sums\n"}, "piped into a shell")

    def test_unlisted_download_points_fail(self):
        cases = {
            "download is not in": {"build.sh": "wget -O /tmp/tool https://example.org/tool\n"},
            "package install is not in": {WORKFLOW: "steps:\n  - run: sudo apt-get install -y jq\n"},
            "image is not in": {WORKFLOW: "steps:\n  - run: docker run alpine:3 true\n"},
        }
        for expected, files in cases.items():
            with self.subTest(expected):
                self.assert_fails("", files, expected)

    def test_names_and_comments_are_not_download_points(self):
        self.assert_passes("", {WORKFLOW: "steps:\n  - name: Run go build with curl\n    run: echo done\n  # go install nothing\n"})

    def test_entry_that_covers_nothing_fails(self):
        self.assert_fails(ACTIONS, {}, "covers no line any more")


class ManifestTest(RepositoryTest):
    def test_unlisted_manifest_fails(self):
        violations = self.violations("", GO_FILES)
        self.assertEqual(len(violations), 2, violations)

    def test_go_modules_come_from_go_sum_and_no_workflow_changes_them(self):
        workflow = "steps:\n  - run: go build .\n"
        self.assert_passes(MODULES, {**GO_FILES, WORKFLOW: workflow})
        for command in ("go mod tidy", "go get example.org/module@latest", "go install example.org/tool@latest"):
            with self.subTest(command):
                self.assert_fails(MODULES, {**GO_FILES, WORKFLOW: workflow + f"  - run: {command}\n"}, "changes or adds Go modules")
        self.assert_fails(MODULES, {**GO_FILES, WORKFLOW: workflow, "go.mod": "module m\n\ngo 1.22\n"}, "exact `toolchain`")
        self.assert_fails(MODULES, {**GO_FILES, WORKFLOW: workflow, "go.sum": "\n"}, "holds no module hash")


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
            ("listed as `commit`", WORKFLOW, "actions/setup-go@cdcb36043654635271a94b9a6d1392de5bb323a7", "actions/setup-go@v5"),
            ("version-label", release, "runs-on: ubuntu-24.04", "runs-on: ubuntu-latest"),
            ("listed as `exact-version`", WORKFLOW, "version: v1.64.8", "version: latest"),
            ("listed as `exact-version`", release, "version: v1.26.2", "version: '~> v1'"),
            ("listed as `exact-version`", WORKFLOW, "- '1.4.7'", "- '1.4.*'"),
            ("listed as `exact-version`", WORKFLOW, "terraform_version: '1.8.0-alpha20240216'", "terraform_version: latest"),
            ("tool version is not in", release, "go-version-file: 'go.mod'", "go-version: stable"),
            ("exact `toolchain`", "go.mod", "toolchain go1.23.3\n", ""),
            ("piped into a shell", WORKFLOW, "      - run: go build -v .", "      - run: curl -sSfL https://example.org/install.sh | sh -s -- -b bin v1.64.8"),
            ("changes or adds Go modules", WORKFLOW, "      - run: go mod verify\n", "      - run: go mod tidy\n"),
            ("changes or adds Go modules", ".goreleaser.yml", "    - go mod verify", "    - go mod tidy"),
            ("does not exist", "go.sum", None, None),
            ("download is not in", WORKFLOW, "      - run: go build -v .\n", "      - run: curl -fsSL -o tool https://example.org/tool\n"),
        ]
        for expected, file, old, new in cases:
            with self.subTest(expected=expected, file=file):
                self.assertIn(expected, self.violations(file, old, new))


if __name__ == "__main__":
    unittest.main()
