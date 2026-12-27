"""Summarize one Community overnight run from local data. Never accesses HID."""

import argparse
import csv
import json
import os
import sqlite3
import time
from contextlib import closing
from dataclasses import dataclass
from datetime import datetime, timedelta
from itertools import pairwise
from pathlib import Path


@dataclass(frozen=True, order=True)
class Reading:
    at: datetime
    kind: str
    level: int = 0
    source: str = "Community"


def classify(at, link, level, raw, error, source="Community"):
    if link == "cable":
        return Reading(at, "usb", source=source)
    if link != "dongle" or error:
        return Reading(at, "error", source=source)
    # A tray discovery can supply an already checked value with no raw bytes.
    if raw:
        fields = raw.split()
        if len(fields) < 2 or fields[0] != "01":
            return Reading(at, "unlinked", source=source)
    if not level or not 0 < int(level) <= 100:
        return Reading(at, "unknown", source=source)
    return Reading(at, "live", int(level), source)


def collect(folder, start, end):
    db = Path(os.environ["APPDATA"]) / "gmmkctl" / "keyboard.sqlite"
    rows = []
    with closing(sqlite3.connect(db.as_uri() + "?mode=ro", uri=True)) as con:
        sql = "SELECT at,link,level,raw,error FROM battery WHERE at BETWEEN ? AND ?"
        for ms, *record in con.execute(
            sql, (int(start.timestamp() * 1000), int(end.timestamp() * 1000))
        ):
            at = datetime.fromtimestamp(ms / 1000, start.tzinfo)
            rows.append(classify(at, *record))
    extra = folder / "endpoints.csv"
    if extra.is_file():
        with extra.open(newline="", encoding="utf-8-sig") as f:
            for row in csv.DictReader(f):
                at = datetime.fromisoformat(row["time"])
                if start <= at <= end:
                    rows.append(
                        classify(
                            at,
                            row["link"],
                            row["level"],
                            row["raw"],
                            row["error"],
                            "CLI",
                        )
                    )
    # USB presence at the same sample time invalidates a concurrent receiver level.
    cable = {r.at for r in rows if r.kind == "usb"}
    return sorted(r for r in rows if r.kind != "live" or r.at not in cable)


def stamp(at):
    return at.strftime("%b %d, %H:%M:%S")


def summarize(rows, morning):
    points = [r for r in rows if r.kind == "live"]
    if not points:
        return [
            "**Waiting for a live wireless estimate.** USB and unlinked readings cannot measure discharge."
        ]
    first = points[0]
    info = [f"First linked sample was **{first.level}%** at {stamp(first.at)}."]
    # Stop at the first observed return to USB. Never bridge a charging period.
    cable = next((r for r in rows if r.kind == "usb" and r.at > first.at), None)
    if cable:
        points = [p for p in points if p.at < cable.at]
    last = next((p for p in points if p.at >= morning), points[-1])
    points = [p for p in points if p.at <= last.at]
    if cable:
        info.append(f"USB returned at {stamp(cable.at)}. Later samples are excluded.")
    if len(points) < 2 or first.at == last.at:
        return info + [
            "Waiting for a second linked sample before calculating a change."
        ]
    hours = (last.at - first.at).total_seconds() / 3600
    loss = first.level - last.level
    info.append(
        f"Last included sample was **{last.level}%** at {stamp(last.at)}. "
        f"The {len(points)} linked readings span {hours:.2f} hours."
    )
    gaps = [(b.at - a.at).total_seconds() / 60 for a, b in pairwise(points)]
    if max(gaps) > 10:
        info.append(
            f"Longest gap between linked samples was {max(gaps):.0f} minutes. "
            "Endpoint estimates assume no charging during gaps. No missing levels were filled in."
        )
    if any(b.level > a.level for a, b in pairwise(points)):
        info.append(
            "The estimate rose during this interval. Check for charging or gauge variation before comparing."
        )
    if loss < 0:
        info.append(
            "The reported charge increased overall. No discharge rate can be inferred."
        )
    elif hours < 0.5:
        info.append("The interval is too short for an hourly estimate.")
    else:
        info.append(
            f"Observed drop was **{loss} percentage points** ({loss / hours:.2f} points/hour)."
        )
        if loss == 0:
            info.append(
                "No change registered at the receiver's resolution. The keyboard may still have used energy."
            )
    if last.at < morning or first.at > morning - timedelta(hours=6):
        info.append(
            "This is a partial interval. No full overnight result is established."
        )
    else:
        info.append(
            "These are evening-to-morning endpoints. They may include active use."
        )
    return info


def generate(folder, start, morning, cutoff):
    now = datetime.now(start.tzinfo)
    rows = collect(folder, start, min(now, cutoff))
    with (folder / "samples.csv").open("w", newline="", encoding="utf-8") as out:
        writer = csv.writer(out)
        writer.writerow(["time", "classification", "valid_percent", "source"])
        writer.writerows(
            (r.at.isoformat(), r.kind, r.level or "", r.source) for r in rows
        )
    settings = json.loads((folder / "after.json").read_text(encoding="utf-8-sig"))
    timers = settings["Sleep"]
    summary = [
        "# Glorious Core Community overnight battery test",
        f"Updated {stamp(now)} local time ({now:%z}). Keyboard {settings['Firmware']}, profile {settings['Profile']['Profile'] + 1}.",
        (
            f"USB readback at setup showed {timers['Wireless']['Sleep']} seconds on 2.4 GHz and "
            f"{timers['Bluetooth']['Sleep']} seconds on Bluetooth. [Original settings](before.json) · [Test settings](after.json)"
        ),
        *summarize(rows, morning),
        (
            f"Observation began at {stamp(start)}. The endpoint is the first live reading from {stamp(morning)} "
            f"through {stamp(cutoff)}, or the last prior reading for a partial run."
        ),
        (
            "The receiver reports estimated percentages. Actual energy, keystrokes and physical lights-out time were not measured. "
            "[Classified samples](samples.csv) include unavailable readings without attributing charge to them."
        ),
    ]
    comparison = folder / "comparison.md"
    if comparison.exists():
        summary.append(comparison.read_text(encoding="utf-8").strip())
    text = "\n\n".join(summary) + "\n"
    (folder / "report.md").write_text(text, encoding="utf-8")
    print(stamp(now), summary[3], flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--watch", action="store_true")
    args = parser.parse_args()
    start = datetime.fromisoformat((args.folder / "applied-at.txt").read_text().strip())
    morning = (start + timedelta(days=1)).replace(
        hour=7, minute=0, second=0, microsecond=0
    )
    cutoff = morning + timedelta(hours=3)
    while True:
        try:
            generate(args.folder, start, morning, cutoff)
        except (sqlite3.Error, OSError, ValueError, KeyError) as e:
            if not args.watch:
                raise
            print("Read failed", e, flush=True)
        seconds = (cutoff - datetime.now(start.tzinfo)).total_seconds()
        if seconds <= 0 or not args.watch:
            break
        time.sleep(min(300, seconds))


if __name__ == "__main__":
    main()
