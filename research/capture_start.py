"""Capture one live starting estimate after the USB cable is removed.

Community continues its regular five-minute monitoring. No timer writes,
startup registration, key monitoring or overnight changes to system power.
"""

import csv
import subprocess
import sys
import time
from datetime import datetime, timedelta
from pathlib import Path

CLI = Path(__file__).resolve().parents[1] / "bin" / "gmmkctl.exe"


def run(*args):
    return subprocess.run(
        [str(CLI), *args],
        check=False,
        capture_output=True,
        text=True,
        errors="replace",
        timeout=12,
        creationflags=subprocess.CREATE_NO_WINDOW,
    )


def wireless_only():
    devices = run("devices")
    rows = devices.stdout.splitlines()
    return (
        devices.returncode == 0
        and len(rows) == 1
        and rows[0].split()[:4] == ["dongle", "3794:B316", "release", "106"]
    )


def log(message):
    print(
        datetime.now().astimezone().isoformat(timespec="seconds"), message, flush=True
    )


def main(folder):
    # The host's clock and saved timestamp use the same local time zone.
    applied = datetime.fromisoformat((folder / "applied-at.txt").read_text().strip())
    limit = applied + timedelta(hours=9)
    output = folder / "endpoints.csv"
    log(f"Waiting for the V106 receiver alone until {limit.isoformat()}")
    while datetime.now().astimezone() < limit:
        try:
            if wireless_only():
                log("USB absent, waiting for the radio to settle")
                time.sleep(6)
                for attempt in range(3):
                    if not wireless_only():
                        break
                    sample = run(
                        "log", "--via", "dongle", "--for", "1s", "--out", str(output)
                    )
                    if sample.returncode == 0 and output.is_file():
                        with output.open(newline="") as stream:
                            rows = list(csv.DictReader(stream))
                        if rows and rows[-1]["level"] and not rows[-1]["error"]:
                            log(
                                f"Live starting estimate {rows[-1]['level']}%. Community will keep sampling."
                            )
                            return
                    if attempt < 2:
                        time.sleep(35)
                log(
                    "No initial estimate. Check Community's five-minute history for later readings."
                )
                return
        except (OSError, subprocess.TimeoutExpired) as exc:
            log(str(exc))
        time.sleep(15)
    log("No wireless switch observed in the starting window.")


if __name__ == "__main__":
    main(Path(sys.argv[1]).resolve())
