"""Copy representative real tickets into a fixtures directory.

Usage: python3 -I pick_real.py <source_dir> <dest_dir>
Each category takes up to two tickets; a ticket is used in only one category.
"""
import os
import shutil
import sys


def has(data, seq):
    """Return True if seq occurs anywhere in data."""
    return seq in data


CATEGORIES = [
    ("tiny", lambda b: len(b) < 200),
    ("small", lambda b: 600 <= len(b) < 800),
    ("medium", lambda b: 1400 <= len(b) < 1700),
    ("barcode", lambda b: 3800 <= len(b) < 4100 and has(b, b"\x1dk")),
    ("downloaded", lambda b: has(b, b"\x1d*") and has(b, b"\x1d/")),
    ("raster", lambda b: has(b, b"\x1dv0")),
    ("upsidedown", lambda b: has(b, b"\x1b{\x01")),
    ("reverse", lambda b: has(b, b"\x1dB\x01")),
    ("codepage", lambda b: has(b, b"\x1bt")),
    ("drawer", lambda b: has(b, b"\x1bp")),
    ("large20k", lambda b: 19000 <= len(b) < 21000),
    ("large34k", lambda b: 33000 <= len(b) < 35000),
    ("huge", lambda b: len(b) >= 100000),
]


def main(src, dst):
    """Pick tickets per category and copy them as <category>-<n>.bin."""
    os.makedirs(dst, exist_ok=True)
    picked, used = {}, set()
    for name in sorted(f for f in os.listdir(src) if f.endswith(".bin")):
        data = open(os.path.join(src, name), "rb").read()
        for cat, test in CATEGORIES:
            chosen = picked.setdefault(cat, [])
            if len(chosen) < 2 and name not in used and test(data):
                chosen.append(name)
                used.add(name)
                break
    for cat, names in picked.items():
        for i, name in enumerate(names, 1):
            shutil.copyfile(os.path.join(src, name), os.path.join(dst, f"{cat}-{i}.bin"))
            print(f"{cat}-{i}.bin <- {name}")


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
