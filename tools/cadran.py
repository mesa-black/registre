# Registre's background: the dial of the probe. One ring a day, 288 ticks on
# each (one measurement every five minutes), the hours longer; the days
# widen outward from the opening, in the centre. One tick missing on one
# ring: an outage, its gap kept. Deterministic.
import math, sys
cx, cy = 500, 500
out = []
d = []
for day in range(6):
    r = 150 + day * 62
    for k in range(288):
        if day == 3 and 200 <= k <= 203:   # the gap of an outage
            continue
        a = k / 288 * 2 * math.pi - math.pi / 2
        hour = k % 12 == 0
        l = 16 if hour else (8 if k % 6 == 0 else 4)
        x1, y1 = cx + r * math.cos(a), cy + r * math.sin(a)
        x2, y2 = cx + (r + l) * math.cos(a), cy + (r + l) * math.sin(a)
        d.append(f"M{x1:.1f} {y1:.1f}L{x2:.1f} {y2:.1f}")
    out.append(f'<circle cx="{cx}" cy="{cy}" r="{r}" stroke-width=".6"/>')
out.append(f'<path stroke-width=".9" d="{"".join(d)}"/>')
# the centre: the opening. The hand that turns is the page's (style.css).
out.append(f'<circle cx="{cx}" cy="{cy}" r="5"/><circle cx="{cx}" cy="{cy}" r="60" stroke-width=".6" stroke-dasharray="2 6"/>')
svg = ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 1000" fill="none" stroke="#000" stroke-linecap="round">\n'
       + "\n".join(out) + "\n</svg>\n")
open(sys.argv[1], "w").write(svg); print(len(svg))
