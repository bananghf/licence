"""Run with python3 test_replay.py /path/to/replay. Only synthetic quotes."""
import subprocess
import sys
import tempfile
import unittest
from datetime import datetime, timedelta
from pathlib import Path

BINARY = Path(sys.argv.pop(1)).resolve()
HEADER = "<DATE>\t<TIME>\t<OPEN>\t<HIGH>\t<LOW>\t<CLOSE>\t<TICKVOL>\t<VOL>\t<SPREAD>"
START = datetime(2024, 2, 29)
BASE = [(2000, 2000.50, 1999.50, 2000)] * 14
BUY = BASE + [(2000, 2001, 2000, 2001)]
SELL = BASE + [(2000, 2000, 1999, 1999)]


def rows(bars, start=START):
    for i, bar in enumerate(bars):
        t = start + timedelta(minutes=i)
        o, h, l, c, *spread = bar
        yield f"{t:%Y.%m.%d\t%H:%M:%S}\t{o}\t{h}\t{l}\t{c}\t10\t0\t{spread[0] if spread else 4}"


def rising(count):
    return [(2001 + i*.05, 2001 + (i+1)*.05, 2001 + i*.05, 2001 + (i+1)*.05)
            for i in range(count)]


class ReplayTests(unittest.TestCase):
    def invoke(self, *args, ok=True):
        r = subprocess.run([BINARY, *args], capture_output=True, text=True)
        self.assertEqual(r.returncode, 0 if ok else 1, r.stderr or r.stdout)
        if not ok:
            self.assertIn("Ошибка:", r.stderr)
            self.assertNotIn("P&L", r.stdout)
        return r.stdout

    def replay(self, data, *args, ok=True):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "mt5.tsv"
            path.write_bytes(("\r\n".join([HEADER, *data]) + "\r\n").encode("utf-8-sig"))
            return self.invoke(path, *args, ok=ok)

    def test_sample(self):
        out = self.invoke("--sample")
        self.assertIn("СИНТЕТИЧЕСКИЙ", out)
        self.assertEqual(out, self.invoke("--sample"))
        self.assertRegex(out, r"сделки: [1-9]")

    def test_conversion_never_silently_merges_different_prices(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "source.csv"
            bar = "2025.10.26,19:00,2000,2002,1998,2000,0\n"
            path.write_text(bar + bar + bar.replace("1998", "1997"))
            cmd = [sys.executable, Path(__file__).with_name("convert_csv.py"), path,
                   "--spread-points", "200"]
            raw = subprocess.check_output(cmd, text=True)
            self.assertEqual(len(raw.splitlines()), 4)
            result = subprocess.run(cmd + ["--skip-repeated-hour"], check=True,
                                    capture_output=True, text=True)
            header, first, conflict = result.stdout.splitlines()
            self.assertEqual(header, HEADER)
            self.assertTrue(first.endswith("\t200"))
            self.assertIn("skipped: 1", result.stderr)
            self.replay([first, conflict], ok=False)

    def test_strict_input(self):
        good = next(rows(BASE))
        for bad in ["", HEADER, good.replace("\t", ","), good + "\t",
                    good.replace("2024", "2023"), good.replace(":00:00", ":00:01"),
                    good.replace("2000.5", "1999"), good.replace("2000", "nan"),
                    good.replace("2000", "2000x"), good[:-1] + "-1", good[:-1] + "4.5"]:
            with self.subTest(bad=bad):
                self.replay([bad], ok=False)
        self.replay([], ok=False)
        self.replay([good, good], ok=False)
        self.replay(reversed(list(rows(BASE))), ok=False)
        for args in [(), ("--sample", "--point", "0"), ("--sample", "--equity", "-1")]:
            self.invoke(*args, ok=False)

    def test_only_next_open_and_round_trip_costs(self):
        self.assertIn("сделки: 0", self.replay(rows(BUY)))
        data = list(rows(BUY + [(2002,)*4]))
        out = self.replay(data)
        # Entry 2002.07, exit 2001.97; 0.36 lots at 163 USD risk/lot incl. commission.
        self.assertIn("Сигналы: 1, сделки: 1", out)
        self.assertIn("конец=1", out)
        self.assertIn("P&L нетто=-6.12", out)
        self.assertIn("P&L нетто=-3.06", self.replay(data, "--equity", "5000"))
        self.assertIn("P&L нетто=-5.40", self.replay(data, "--point", "0.005"))
        self.assertIn("спред=1", self.replay(data, "--point", "0.1"))
        self.assertIn("риск/уровни=1", self.replay(data, "--equity", "100"))

    def test_worst_first_and_short_ask(self):
        for setup, bar in [(BUY, (2002, 2005, 2000.54, 2002)),
                           (SELL, (1998, 1999.46, 1995, 1998))]:
            out = self.replay(rows(setup + [bar]))
            self.assertIn("SL=1 TP=0", out)
            self.assertIn("P&L нетто=-58.68", out)
        out = self.replay(rows(SELL + [(1998, 1999.45, 1995, 1998)]))
        self.assertIn("SL=0 TP=1", out)
        self.assertIn("P&L нетто=76.32", out)

    def test_reward_rounded_up_from_requested_entry(self):
        setup = BASE + [(2000, 2001.05, 2000, 2001.05)]
        # 151 ticks of risk, 227 ticks of reward from 2002.04, not from 2002.07.
        for high, tp in [(2004.30, 0), (2004.31, 1)]:
            out = self.replay(rows(setup + [(2002, high, 2002, 2002)]))
            self.assertIn(f"TP={tp}", out)

    def test_gaps_and_latches(self):
        gap = list(rows(BUY)) + list(rows([(2002,)*4], START + timedelta(minutes=16)))
        self.assertIn("Пропуски: разрыв=1", self.replay(gap))
        new_day = list(rows(BUY + [(2002,)*4], START + timedelta(days=1)))
        for price, hard, trades in [(1996, 0, 2), (1980, 1, 1)]:
            data = list(rows(BUY + [(2002,)*4, (price,)*4]))
            out = self.replay(data + new_day)
            self.assertIn(f"дневных=1 от пика={hard}", out)
            self.assertIn(f"сделки: {trades},", out)
            self.assertIn("SL=1", out)
        self.assertIn("P&L нетто=-222.12", self.replay(rows(BUY + [(2002,)*4, (1996,)*4])))
        self.assertIn("P&L нетто=76.32", self.replay(rows(BUY + [(2002,)*4, (2010,)*4])))

    def test_position_restrictions(self):
        out = self.replay(rows(BUY + rising(10)))
        self.assertIn("максимум позиций: 3", out)
        self.assertIn("пауза=6", out)
        self.assertIn("лимит=1", out)
        self.assertIn("убыток=1", self.replay(rows(BUY + rising(3) + [(2001,)*4])))
        out = self.replay(rows(BUY + [(2000,)*4]*2 + [(1999.4,)*4]*2))
        self.assertIn("разворот=1", out)

    def test_daily_stop_flattens_before_recovery(self):
        # Two profitable longs at midnight; low breaches day floor but not their SL.
        data = BUY + rising(4) + [(2002.9, 2003, 2000.1, 2002.9), (2003,)*4]
        out = self.replay(rows(data, START.replace(hour=23, minute=41)))
        self.assertIn("SL=0 TP=0 защита=2", out)
        self.assertIn("дневных=1 от пика=0", out)
        self.assertIn("разрыв=0 защита=1", out)


if __name__ == "__main__":
    unittest.main()
