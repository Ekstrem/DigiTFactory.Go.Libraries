#!/usr/bin/env python3
"""Validate that required Go packages execute real tests without skips."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path


class ManifestError(ValueError):
    """The Go test event stream does not satisfy the required manifest."""


def load_events(path: Path) -> list[dict[str, object]]:
    events: list[dict[str, object]] = []
    for line_number, line in enumerate(path.read_text(encoding="utf-8-sig").splitlines(), 1):
        if not line.strip():
            continue
        try:
            value = json.loads(line)
        except json.JSONDecodeError as exc:
            raise ManifestError(f"invalid Go test JSON at line {line_number}: {exc}") from exc
        if not isinstance(value, dict):
            raise ManifestError(f"Go test event at line {line_number} is not an object")
        events.append(value)
    return events


def validate(events: list[dict[str, object]], required_packages: list[str]) -> dict[str, int]:
    required = set(required_packages)
    if not required:
        raise ManifestError("requiredPackages must not be empty")

    passed_tests: dict[str, set[str]] = {package: set() for package in required}
    failures: list[str] = []
    for event in events:
        package = event.get("Package")
        if package not in required:
            continue
        action = event.get("Action")
        test = event.get("Test")
        if action == "skip":
            failures.append(f"unexpected skip: {package} {test or '<package>'}")
        if action == "fail":
            failures.append(f"test failure: {package} {test or '<package>'}")
        if action == "pass" and isinstance(test, str) and test and "/" not in test:
            passed_tests[str(package)].add(test)

    for package in required_packages:
        if not passed_tests[package]:
            failures.append(f"required package executed no top-level tests: {package}")
    if failures:
        raise ManifestError("\n".join(failures))
    return {package: len(passed_tests[package]) for package in required_packages}


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--events", required=True, type=Path, help="go test -json output")
    parser.add_argument("--manifest", required=True, type=Path)
    args = parser.parse_args(argv)
    try:
        manifest = json.loads(args.manifest.read_text(encoding="utf-8"))
        if not isinstance(manifest, dict) or not isinstance(manifest.get("requiredPackages"), list):
            raise ManifestError("manifest requiredPackages must be a list")
        required = manifest["requiredPackages"]
        if not all(isinstance(package, str) and package for package in required):
            raise ManifestError("every required package must be a non-empty string")
        counts = validate(load_events(args.events), required)
    except (OSError, ManifestError, json.JSONDecodeError) as exc:
        print(f"Go test manifest FAILED: {exc}", file=sys.stderr)
        return 1
    for package, count in counts.items():
        print(f"PASS {package}: {count} top-level tests")
    print(f"Go test manifest PASS: {len(counts)} required packages")
    return 0


if __name__ == "__main__":
    sys.exit(main())
