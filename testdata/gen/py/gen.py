"""Generate synthetic ESC/POS fixtures with python-escpos.

Usage: testdata/gen/py/.venv/bin/python -I testdata/gen/py/gen.py testdata/synthetic
"""
import os
import sys

from escpos.printer import Dummy
from PIL import Image, ImageDraw

OUT = sys.argv[1]


def new():
    """Return a fresh in-memory printer."""
    return Dummy(profile="TM-T88V")


def save(name, p):
    """Write the printer's buffered bytes to OUT/name."""
    with open(os.path.join(OUT, name), "wb") as f:
        f.write(p.output)
    print("wrote", name)


def logo():
    """Return a 200x80 1-bit test image."""
    im = Image.new("1", (200, 80), 1)
    d = ImageDraw.Draw(im)
    d.rectangle([2, 2, 197, 77], outline=0, width=4)
    d.ellipse([20, 15, 70, 65], fill=0)
    d.text((90, 30), "LOGO", fill=0)
    return im


for impl in ("bitImageRaster", "graphics", "bitImageColumn"):
    p = new()
    p.image(logo(), impl=impl, center=True)
    p.cut()
    save(f"py-image-{impl}.bin", p)

p = new()
p.qr("https://example.com/py", native=True, size=5)
p.cut()
save("py-qr.bin", p)

p = new()
p.set(align="center")
p.barcode("4006381333931", "EAN13", height=64, width=3, pos="BELOW", font="A")
p.barcode("{BPY-128", "CODE128", function_type="B")
p.cut()
save("py-barcode.bin", p)

p = new()
p.cashdraw(2)
p.buzzer(times=2, duration=4)
p.text("Beep\n")
p.cut(mode="PART")
save("py-events.bin", p)

p = new()
p._raw(b"\x1bt\x13Precio 5\xd5\n\x1bt\x10Caf\xe9 \x80\n")
p.set(bold=True, double_height=True, double_width=True)
p.text("BIG\n")
p.set(normal_textsize=True, invert=True)
p.text("Inverted\n")
p.cut()
save("py-text.bin", p)
