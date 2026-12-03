import importlib.util
import os
import subprocess
import sys
import tempfile
import unittest

ROOT = os.environ["SA_PLUGIN_ROOT"]
SCRIPT = os.path.join(ROOT, "providers/aws/scripts/build_aws4_library.py")
SAMPLE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "fixtures/sa/diagram/aws4-palette-sample.js")
spec = importlib.util.spec_from_file_location("build_aws4_library", SCRIPT)
lib = importlib.util.module_from_spec(spec)
spec.loader.exec_module(lib)

ENTRIES = lib.palette_entries(lib.read_bundle(SAMPLE))


class Aws4LibraryTest(unittest.TestCase):
    def test_prefix_colour(self):
        self.assertEqual(ENTRIES["mxgraph.aws4.lambda"], ("#ED7100", "Compute"))

    def test_resource_shape_name(self):
        self.assertEqual(ENTRIES["mxgraph.aws4.application_load_balancer"], ("#ED7100", "Compute"))

    def test_spaced_concat(self):
        self.assertEqual(ENTRIES["mxgraph.aws4.secrets_manager"][0], "#DD344C")

    def test_groups_newline(self):
        self.assertIn("mxgraph.aws4.group_vpc2", ENTRIES)
        self.assertEqual(ENTRIES["mxgraph.aws4.group_vpc2"], ("none", "Groups"))

    def test_aws4b_ignored(self):
        self.assertNotIn("mxgraph.aws4.old_thing", ENTRIES)

    def test_retired_allowed_but_not_current(self):
        self.assertEqual(ENTRIES["mxgraph.aws4.data_pipeline"], ("#8C4FFF", "Retired"))
        with tempfile.TemporaryDirectory() as tmp:
            allow = os.path.join(tmp, "allow.txt")
            tsv = os.path.join(tmp, "lib.tsv")
            subprocess.run([sys.executable, SCRIPT, SAMPLE, "--allowlist", allow, "--library", tsv],
                           capture_output=True, text=True, check=True)
            with open(allow, encoding="utf-8") as fh:
                self.assertIn("mxgraph.aws4.data_pipeline", fh.read().split())
            with open(tsv, encoding="utf-8") as fh:
                names = [ln.split("\t")[0] for ln in fh]
            self.assertNotIn("mxgraph.aws4.data_pipeline", names)
            self.assertIn("mxgraph.aws4.lambda", names)

    def test_union_keeps_old(self):
        with tempfile.TemporaryDirectory() as tmp:
            allow = os.path.join(tmp, "allow.txt")
            tsv = os.path.join(tmp, "lib.tsv")
            with open(allow, "w", encoding="utf-8") as fh:
                fh.write("mxgraph.aws4.cloudwatch\n")
            out = subprocess.run([sys.executable, SCRIPT, SAMPLE, "--allowlist", allow, "--library", tsv],
                                 capture_output=True, text=True, check=True).stdout
            self.assertTrue(out.splitlines()[0].startswith("aws4-library\tcorrectness\tpass\t"))
            with open(allow, encoding="utf-8") as fh:
                lines = fh.read().split()
            with open(tsv, encoding="utf-8") as fh:
                names = [ln.split("\t")[0] for ln in fh]
            self.assertIn("mxgraph.aws4.cloudwatch", lines)
            self.assertIn("mxgraph.aws4.lambda", lines)
            self.assertNotIn("mxgraph.aws4.cloudwatch", names)
            self.assertEqual(names, sorted(names))


if __name__ == "__main__":
    unittest.main()
