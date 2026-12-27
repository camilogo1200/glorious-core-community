"""Offline checks for the overnight report. No keyboard or user database."""

import os
import sqlite3
import unittest
from contextlib import closing
from datetime import datetime, timedelta
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

from research.overnight import Reading, classify, collect, summarize

START = datetime.fromisoformat("2026-12-23T23:00:00-05:00")
AM = START + timedelta(hours=8)


class TestOvernight(unittest.TestCase):
    def test_ignore_cached_and_cable(self):
        self.assertEqual(classify(START, "dongle", 90, "00 5a", "").kind, "unlinked")
        self.assertEqual(classify(START, "dongle", 0, "01 00", "").kind, "unknown")
        self.assertEqual(
            classify(START, "dongle", 90, "01 5a", "timeout").kind, "error"
        )
        self.assertEqual(classify(START, "dongle", 90, "", "").kind, "live")
        with TemporaryDirectory() as temp, patch.dict(os.environ, {"APPDATA": temp}):
            folder = Path(temp) / "gmmkctl"
            folder.mkdir()
            with closing(sqlite3.connect(folder / "keyboard.sqlite")) as con:
                con.execute("CREATE TABLE battery(at, link, level, raw, error)")
                for link in ("cable", "dongle"):
                    con.execute(
                        "INSERT INTO battery VALUES (?,?,97,'01 61','')",
                        (int(START.timestamp() * 1000), link),
                    )
                con.commit()
            rows = collect(folder, START, AM)
            self.assertEqual([r.kind for r in rows], ["usb"])
            self.assertIn("Waiting", summarize(rows, AM)[0])

    def test_gaps_do_not_create_fake_levels(self):
        readings = [
            Reading(START, "live", 91),
            Reading(START + timedelta(minutes=5), "unlinked"),
            Reading(AM, "live", 87),
            Reading(AM + timedelta(minutes=10), "live", 85),
        ]
        report = " ".join(summarize(readings, AM))
        self.assertIn("0.50 points/hour", report)
        self.assertIn("480 minutes", report)
        self.assertIn("2 linked readings", report)

    def test_stop_before_charging(self):
        readings = [
            Reading(START, "live", 91),
            Reading(START + timedelta(hours=1), "live", 90),
            Reading(START + timedelta(hours=2), "usb"),
            Reading(AM, "live", 100),
        ]
        report = " ".join(summarize(readings, AM))
        self.assertIn("USB returned", report)
        self.assertIn("partial interval", report)
        self.assertNotIn("100%", report)
