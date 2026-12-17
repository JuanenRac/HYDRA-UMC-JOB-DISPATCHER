#!/usr/bin/env python3
# =============================================================================
# HYDRA-UMC-JOB-DISPATCHER - tools/hold_coverage_floor.py
# Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
# GPL-3.0-or-later - see LICENSE
# =============================================================================
"""Fail when the statement coverage of the Go tests is under the floor of docs/coverage_threshold.json.

    python tools/hold_coverage_floor.py cover.out docs/coverage_threshold.json

The first file is a coverage profile written by `go test -coverprofile`; the second one holds a floor in percent for "statements".
Generated code (the protocol buffer files) is not counted. The figure is printed so that a run shows what the floor can be raised to.
"""
from __future__ import annotations

import json
import sys

GENERATED = ("/healthpb/",)


def statements(profile: str) -> tuple[int, int]:
    """(covered, total) statements of a coverage profile, leaving out generated files."""
    covered = total = 0
    for line in profile.splitlines()[1:]:
        if not line.strip() or any(part in line for part in GENERATED):
            continue
        fields = line.rsplit(" ", 2)
        if len(fields) != 3:
            continue
        count = int(fields[2])
        number = int(fields[1])
        total += number
        if count > 0:
            covered += number
    return covered, total


def percent(covered: int, total: int) -> float:
    """The share of statements that ran, 0 for an empty profile."""
    return 100 * covered / total if total else 0.0


def below_floor(value: float, floor: dict) -> list[str]:
    """What is under the floor, one sentence each (empty when the floor holds)."""
    if value < floor["statements"]:
        return [f"statements {value:.2f} % is under the floor of {floor['statements']} %"]
    return []


def main(argv: list[str]) -> int:
    if len(argv) != 3:
        print("usage: hold_coverage_floor.py <cover.out> <coverage_threshold.json>", file=sys.stderr)
        return 2
    with open(argv[1], encoding="utf-8") as handle:
        profile = handle.read()
    with open(argv[2], encoding="utf-8") as handle:
        floor = json.load(handle)
    covered, total = statements(profile)
    value = percent(covered, total)
    print(f"statements {value:.2f} % ({covered}/{total}), floor {floor['statements']}")
    problems = below_floor(value, floor)
    for problem in problems:
        print(f"COVERAGE=FAIL {problem}", file=sys.stderr)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
