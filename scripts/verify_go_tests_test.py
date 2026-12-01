import unittest

from verify_go_tests import ManifestError, validate


class VerifyGoTestsTests(unittest.TestCase):
    def test_valid_required_package_passes(self):
        counts = validate([
            {"Package": "example/a", "Test": "TestOne", "Action": "pass"},
            {"Package": "example/a", "Action": "pass"},
        ], ["example/a"])
        self.assertEqual({"example/a": 1}, counts)

    def test_subtest_does_not_replace_missing_top_level_pass(self):
        with self.assertRaisesRegex(ManifestError, "executed no top-level tests"):
            validate([
                {"Package": "example/a", "Test": "TestOne/sub", "Action": "pass"},
            ], ["example/a"])

    def test_missing_package_fails(self):
        with self.assertRaisesRegex(ManifestError, "required package"):
            validate([], ["example/a"])

    def test_skip_fails_even_with_other_passing_test(self):
        with self.assertRaisesRegex(ManifestError, "unexpected skip"):
            validate([
                {"Package": "example/a", "Test": "TestOne", "Action": "pass"},
                {"Package": "example/a", "Test": "TestTwo", "Action": "skip"},
            ], ["example/a"])

    def test_package_failure_fails(self):
        with self.assertRaisesRegex(ManifestError, "test failure"):
            validate([
                {"Package": "example/a", "Test": "TestOne", "Action": "pass"},
                {"Package": "example/a", "Action": "fail"},
            ], ["example/a"])

    def test_duplicate_top_level_events_count_once(self):
        counts = validate([
            {"Package": "example/a", "Test": "TestOne", "Action": "pass"},
            {"Package": "example/a", "Test": "TestOne", "Action": "pass"},
        ], ["example/a"])
        self.assertEqual(1, counts["example/a"])

    def test_empty_manifest_fails(self):
        with self.assertRaisesRegex(ManifestError, "must not be empty"):
            validate([], [])


if __name__ == "__main__":
    unittest.main()
