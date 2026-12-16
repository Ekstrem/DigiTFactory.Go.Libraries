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

    def test_named_required_tests_pass(self):
        counts = validate([
            {"Package": "example/a", "Test": "TestOne", "Action": "pass"},
            {"Package": "example/a", "Test": "TestTwo", "Action": "pass"},
            {"Package": "example/a", "Action": "pass"},
        ], ["example/a"], {"example/a": ["TestOne", "TestTwo"]})
        self.assertEqual({"example/a": 2}, counts)

    def test_named_required_test_must_pass_exact_top_level_name(self):
        with self.assertRaisesRegex(ManifestError, "required named test did not pass: example/a TestOne"):
            validate([
                {"Package": "example/a", "Test": "TestOne/sub", "Action": "pass"},
                {"Package": "example/a", "Test": "TestOther", "Action": "pass"},
                {"Package": "example/a", "Action": "pass"},
            ], ["example/a"], {"example/a": ["TestOne"]})

    def test_named_required_test_does_not_replace_package_requirement(self):
        with self.assertRaisesRegex(ManifestError, "required package executed no top-level tests"):
            validate([
                {"Package": "example/a", "Test": "TestOne/sub", "Action": "pass"},
            ], ["example/a"], {"example/a": ["TestOne"]})

    def test_named_required_test_failure_is_not_lost(self):
        with self.assertRaisesRegex(ManifestError, "test failure: example/a TestOne"):
            validate([
                {"Package": "example/a", "Test": "TestOne", "Action": "pass"},
                {"Package": "example/a", "Test": "TestOne", "Action": "fail"},
            ], ["example/a"], {"example/a": ["TestOne"]})

    def test_named_required_test_rejects_non_string_name(self):
        with self.assertRaisesRegex(ManifestError, "non-empty top-level name"):
            validate([
                {"Package": "example/a", "Test": "TestOne", "Action": "pass"},
            ], ["example/a"], {"example/a": [[]]})

    def test_empty_manifest_fails(self):
        with self.assertRaisesRegex(ManifestError, "must not be empty"):
            validate([], [])


if __name__ == "__main__":
    unittest.main()
