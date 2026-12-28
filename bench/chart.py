"""Render the README chart from the same raw samples as the full report."""
import json
import math
import statistics
import sys
from pathlib import Path
from xml.sax.saxutils import escape

from report import challenge_rows, median


def chart(cases, extra=()):
    height_px = 390 + (85 + 44 * len(extra) if extra else 0)
    detail = " ".join(f"{name} {ratio:.2f}×." for name, _, _, ratio in extra)
    ranked = sorted((median(c, "unix") / median(c, "direct"), c["name"]) for c in cases)
    ratios = [ratio for ratio, _ in ranked]
    wins = sum(v > 1 for v in ratios)
    ceiling = max(4, 4 * math.ceil(ratios[-1] / 4))
    print(f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 {height_px}" role="img" aria-labelledby="title desc">
  <title id="title">pipec CLI speedup over Bash</title>
  <desc id="desc">{wins} of {len(cases)} workloads faster. Sorted ratios from {min(ratios):.2f} to {max(ratios):.2f} times Bash speed. {detail}</desc>
  <rect width="1000" height="{height_px}" rx="20" fill="#0c1924"/>
  <g font-family="DejaVu Sans, sans-serif" fill="#ecf6ff">''')
    for x, value, label in [
        (42, f"{wins}/{len(cases)}", "Workloads faster"),
        (360, f"{statistics.median(ratios):.2f}×", "Median speedup"),
        (680, f"{ratios[-1]:.2f}×", "Suite peak"),
    ]:
        print(f'    <text x="{x}" y="76" font-size="54" font-weight="bold" letter-spacing="-2">{value}</text>')
        print(f'    <text x="{x+2}" y="109" fill="#a5bfce" font-size="20">{label}</text>')
    for x in [321, 641]:
        print(f'    <path d="M{x} 38v76" stroke="#2c4354" stroke-width="2"/>')
    scale = 176 / ceiling
    for value in [1, ceiling // 3, 2 * ceiling // 3, ceiling]:
        y = 325 - value * scale
        color = "#adc4d2" if value == 1 else "#304658"
        print(f'    <line x1="88" y1="{y:.2f}" x2="958" y2="{y:.2f}" stroke="{color}" stroke-dasharray="5 5"/>')
        print(f'    <text x="73" y="{y+6:.2f}" text-anchor="end" font-size="16" fill="#a5bfce">{value}×</text>')
    step = 870 / len(ratios)
    for i, (ratio, name) in enumerate(ranked):
        height = ratio * scale
        color = "#64e6c0" if ratio > 1 else "#ffa976"
        if i == len(ratios) // 2:
            color = "#f1ff93"
        print(f'    <rect x="{88+(i+0.13)*step:.2f}" y="{325-height:.2f}" width="{step*0.74:.2f}" height="{height:.2f}" rx="3" fill="{color}">'
              f'<title>{escape(name)} · {ratio:.2f}×</title></rect>')
    print(f'''    <path d="M88 325H958" stroke="#496070"/>
    <text x="88" y="362" font-size="17" fill="#a5bfce">Main suite · one bar per workload, sorted by speedup</text>
    <text x="958" y="362" text-anchor="end" font-size="17" fill="#a5bfce">1× = Bash</text>''')
    if extra:
        print('    <path d="M42 388H958" stroke="#304658" stroke-width="2"/>')
        print('    <text x="42" y="428" font-size="23" font-weight="bold">Synthetic ranking trials</text>')
        print('    <text x="958" y="428" text-anchor="end" font-size="18" fill="#a5bfce">Fresh pipec processes vs Bash</text>')
        peak = max(row[3] for row in extra)
        for i, (name, bash, direct, ratio) in enumerate(extra):
            y = 472 + 44 * i
            print(f'    <text x="42" y="{y}" font-size="20">{escape(name)}</text>')
            print(f'    <rect x="258" y="{y-16}" width="440" height="16" rx="4" fill="#243b4b"/>')
            print(f'    <rect x="258" y="{y-16}" width="{440*ratio/peak:.2f}" height="16" rx="4" fill="#64e6c0">'
                  f'<title>Bash {bash:,.2f} ms · pipec {direct:.2f} ms</title></rect>')
            print(f'    <text x="833" y="{y}" text-anchor="end" font-size="19" fill="#a5bfce">{direct:.2f} ms</text>')
            print(f'    <text x="958" y="{y}" text-anchor="end" font-size="22" font-weight="bold">{ratio:.2f}×</text>')
    print("  </g>\n</svg>")


if __name__ == "__main__":
    matrix = Path(sys.argv[1])
    chart(json.loads(matrix.read_text())["cases"], challenge_rows(matrix))
