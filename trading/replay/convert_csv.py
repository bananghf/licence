"""Convert headerless YYYY.MM.DD,HH:MM,O,H,L,C,V rows to replay TSV.

The source lacks spreads. Require an explicit scenario in integer points.
Dates and times are copied as supplied, without inferring a broker timezone.
"""
import argparse
from collections import deque
import csv
from pathlib import Path
import sys


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("file", type=Path)
    parser.add_argument("--spread-points", required=True, type=int)
    parser.add_argument("--skip-repeated-hour", action="store_true",
                        help="skip exact duplicates from the previous 60 minutes, report count")
    args = parser.parse_args()
    if args.spread_points <= 0:
        parser.error("supply a positive spread in points")
    writer = csv.writer(sys.stdout, delimiter="\t", lineterminator="\n")
    writer.writerow("<DATE> <TIME> <OPEN> <HIGH> <LOW> <CLOSE> <TICKVOL> <VOL> <SPREAD>".split())
    recent = deque(maxlen=60)
    skipped = 0
    with args.file.open(encoding="utf-8-sig", newline="") as source:
        for line, row in enumerate(csv.reader(source), 1):
            if len(row) != 7:
                parser.error(f"expected 7 fields on line {line}")
            if args.skip_repeated_hour:
                if row in recent:
                    skipped += 1
                    continue
                recent.append(row)
            date, time, op, high, low, close, volume = row
            writer.writerow([date, time + ":00", op, high, low, close, volume, 0, args.spread_points])
    if skipped:
        print(f"Exact duplicates skipped: {skipped}", file=sys.stderr)


if __name__ == "__main__":
    main()
