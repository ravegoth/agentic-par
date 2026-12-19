"""Draw the README images from bench/results.json and bench/sample.txt.

    bash bench/bench.sh ./par     # measure, writes results.json + sample.txt
    python bench/charts.py        # writes docs/*.svg

Images: hero banner, wall-time scaling, token scaling (light + dark), terminal demo.
Animations are CSS only (no script), off for prefers-reduced-motion, and the resting state is
the finished image, so renderers without animation support still show everything.
"""
import json
import math
from html import escape
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DATA = json.loads((ROOT / "bench" / "results.json").read_text(encoding="utf-8"))
SAMPLE = (ROOT / "bench" / "sample.txt").read_text(encoding="utf-8").splitlines()
DOCS = ROOT / "docs"

SANS = "-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif"
MONO = "ui-monospace,SFMono-Regular,'Cascadia Code',Consolas,Menlo,monospace"
THEMES = {
    "light": dict(bg="#ffffff", ink="#191919", ink2="#666666", grid="#ececec", axis="#c8c8c8",
                  base="#9a9a9a", base2="#b9b9b9", par="#257de0", pill="#e8f1fc"),
    "dark": dict(bg="#0d1117", ink="#efefef", ink2="#9c9c9c", grid="#21262d", axis="#3a414b",
                 base="#7d8590", base2="#5b636e", par="#338ced", pill="#13233a"),
}
ANIM = """<style>
.draw{stroke-dasharray:var(--len);animation:draw 1.6s ease-out .2s backwards}
.fade{animation:fade .6s ease-out backwards}
.rise{animation:rise .7s cubic-bezier(.2,.7,.2,1) backwards}
@keyframes draw{from{stroke-dashoffset:var(--len)}to{stroke-dashoffset:0}}
@keyframes fade{from{opacity:0}}
@keyframes rise{from{opacity:0;transform:translateY(8px)}}
@media (prefers-reduced-motion:reduce){.draw,.fade,.rise{animation:none}}
</style>"""


def svg_open(w, h, label):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" '
            f'font-family="{SANS}" role="img" aria-label="{escape(label)}">\n<title>{escape(label)}</title>\n{ANIM}\n')


def polyline_len(pts):
    return sum(math.dist(a, b) for a, b in zip(pts, pts[1:]))


def pill(x, y, text, t, anchor="start", delay=1.6):
    w = 11 + 8.6 * len(text)
    x0 = x if anchor == "start" else x - w
    return (f'<g class="fade" style="animation-delay:{delay}s"><rect x="{x0:.1f}" y="{y - 17}" width="{w:.1f}" height="26" rx="13" '
            f'fill="{t["pill"]}"/><text x="{x0 + w / 2:.1f}" y="{y + 1}" font-size="14" font-weight="700" '
            f'text-anchor="middle" fill="{t["par"]}">{escape(text)}</text></g>\n')


def line_chart(t, title, subtitle, xs, series, ymap, yticks, ylabel, callout, footer):
    """series: list of (label, values, color, dashed, is_par). ymap: value -> 0..1."""
    W, H = 820, 440
    L, R, TOP, B = 78, 210, 96, 64
    pw, ph = W - L - R, H - TOP - B
    X = lambda i: L + pw * i / (len(xs) - 1)
    Y = lambda v: TOP + ph * (1 - ymap(v))
    o = [svg_open(W, H, title), f'<rect width="{W}" height="{H}" rx="12" fill="{t["bg"]}"/>\n',
         f'<text x="28" y="40" font-size="20" font-weight="700" fill="{t["ink"]}">{escape(title)}</text>\n',
         f'<text x="28" y="64" font-size="13" fill="{t["ink2"]}">{escape(subtitle)}</text>\n']
    for v, lab in yticks:
        y = Y(v)
        o.append(f'<line x1="{L}" y1="{y:.1f}" x2="{L + pw}" y2="{y:.1f}" stroke="{t["grid"]}"/>\n')
        o.append(f'<text x="{L - 10}" y="{y + 4:.1f}" font-size="12" text-anchor="end" fill="{t["ink2"]}">{lab}</text>\n')
    o.append(f'<line x1="{L}" y1="{TOP + ph}" x2="{L + pw}" y2="{TOP + ph}" stroke="{t["axis"]}"/>\n')
    for i, x in enumerate(xs):
        o.append(f'<text x="{X(i):.1f}" y="{TOP + ph + 22}" font-size="12" text-anchor="middle" fill="{t["ink2"]}">{x}</text>\n')
    o.append(f'<text x="{L + pw / 2:.1f}" y="{H - 16}" font-size="12" text-anchor="middle" fill="{t["ink2"]}">{escape(ylabel)}</text>\n')
    o.append(f'<defs><linearGradient id="area" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="{t["par"]}" '
             f'stop-opacity=".28"/><stop offset="1" stop-color="{t["par"]}" stop-opacity="0"/></linearGradient></defs>\n')
    ends = []
    for label, vals, color, dashed, is_par in series:
        pts = [(X(i), Y(v)) for i, v in enumerate(vals)]
        d = "M" + " L".join(f"{x:.1f},{y:.1f}" for x, y in pts)
        if is_par:
            area = d + f" L{pts[-1][0]:.1f},{TOP + ph} L{pts[0][0]:.1f},{TOP + ph} Z"
            o.append(f'<path d="{area}" fill="url(#area)" class="fade" style="animation-delay:1.2s"/>\n')
        dash = ' stroke-dasharray="6 5"' if dashed else ""
        ln = polyline_len(pts)
        cls = "" if dashed else f' class="draw" style="--len:{ln:.0f}"'
        if dashed:
            o.append(f'<g class="fade" style="animation-delay:.4s">')
        o.append(f'<path d="{d}" fill="none" stroke="{color}" stroke-width="{3 if is_par else 2}" '
                 f'stroke-linecap="round" stroke-linejoin="round"{dash}{cls}/>\n')
        if dashed:
            o.append("</g>")
        for k, (x, y) in enumerate(pts):
            o.append(f'<circle cx="{x:.1f}" cy="{y:.1f}" r="{5 if is_par else 4}" fill="{color}" stroke="{t["bg"]}" '
                     f'stroke-width="2" class="fade" style="animation-delay:{0.3 + 1.3 * k / len(pts):.2f}s"/>\n')
        ends.append([pts[-1][1], label, color, is_par])
    # direct labels at line ends, nudged apart
    ends.sort(key=lambda e: e[0])
    for i in range(1, len(ends)):
        if ends[i][0] - ends[i - 1][0] < 34:
            ends[i][0] = ends[i - 1][0] + 34
    for y, label, color, is_par in ends:
        name, val = label
        w = ' font-weight="700"' if is_par else ""
        o.append(f'<g class="fade" style="animation-delay:1.5s"><text x="{L + pw + 14}" y="{y - 2:.1f}" font-size="13"{w} '
                 f'fill="{t["ink"]}">{escape(name)}</text><text x="{L + pw + 14}" y="{y + 14:.1f}" font-size="12" '
                 f'fill="{t["ink2"]}">{escape(val)}</text></g>\n')
    o.append(pill(W - 28, 42, callout, t, anchor="end"))
    o.append(f'<text x="{W - 28}" y="{H - 16}" font-size="11" text-anchor="end" fill="{t["ink2"]}">{escape(footer)}</text>\n')
    o.append("</svg>\n")
    return "".join(o)


def time_chart(t):
    rows = DATA["time"]
    xs = [r["jobs"] for r in rows]
    seq = [r["sequential_ms"] / 1000 for r in rows]
    par = [r["par_ms"] / 1000 for r in rows]
    top = math.ceil(max(seq) / 10) * 10
    speed = seq[-1] / par[-1]
    return line_chart(
        t, "Wall time vs number of jobs", "each job waits ~1 s (a request, a build step, a test shard) · par default -j 8",
        xs, [(("one tool call per job", f"{seq[-1]:.1f} s for {xs[-1]} jobs"), seq, t["base"], False, False),
             (("par, 1 tool call", f"{par[-1]:.1f} s for {xs[-1]} jobs"), par, t["par"], False, True)],
        lambda v: v / top, [(v, f"{v} s") for v in range(0, top + 1, 10)], "parallel jobs",
        f"{speed:.1f}× faster", f"bench/bench.sh · median of 3 · {DATA['os']}")


def token_chart(t):
    rows = DATA["tokens"]
    xs = [r["logs"] for r in rows]
    a = [r["tokens_tail"] for r in rows]
    b = [r["tokens_tail_grep"] for r in rows]
    c = [r["tokens_par"] for r in rows]
    lo, hi = 2, 5  # log10 axis: 100 .. 100k
    ymap = lambda v: (math.log10(v) - lo) / (hi - lo)
    cut = 100 * (1 - c[-1] / a[-1])
    return line_chart(
        t, "Tokens the agent reads vs number of logs", "task: check service logs for problems · log scale · counted with ttok",
        xs, [(("tail each log", f"{a[-1]:,} tokens, {xs[-1]} calls"), a, t["base"], False, False),
             (("tail | grep each log", f"{b[-1]:,} tokens, {xs[-1]} calls"), b, t["base2"], True, False),
             (("par map --dedupe", f"{c[-1]:,} tokens, 1 call"), c, t["par"], False, True)],
        ymap, [(100, "100"), (1000, "1k"), (10000, "10k"), (100000, "100k")], "service logs checked",
        f"−{cut:.1f}% tokens", f"bench/bench.sh · {DATA['os']}")


def hero():
    rows_t, rows_k = DATA["time"], DATA["tokens"]
    speed = rows_t[-1]["sequential_ms"] / rows_t[-1]["par_ms"]
    cut = 100 * (1 - rows_k[-1]["tokens_par"] / rows_k[-1]["tokens_tail"])
    n = rows_k[-1]["logs"]
    W, H = 900, 250
    stats = [(f"{speed:.1f}×", "faster", f"{rows_t[-1]['jobs']} jobs, one call"),
             (f"−{cut:.1f}%", "tokens", f"checking {n} logs"),
             (f"{n} → 1", "tool calls", "no subagent needed")]
    o = [svg_open(W, H, "par: run many shell commands in one tool call"),
         '<defs><linearGradient id="bg" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#0b1220"/>'
         '<stop offset=".55" stop-color="#101a33"/><stop offset="1" stop-color="#1b1440"/></linearGradient>'
         '<linearGradient id="ink" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#6fb5ff"/>'
         '<stop offset="1" stop-color="#b48cff"/></linearGradient>'
         '<radialGradient id="glow" cx=".18" cy=".1" r=".7"><stop offset="0" stop-color="#338ced" stop-opacity=".35"/>'
         '<stop offset="1" stop-color="#338ced" stop-opacity="0"/></radialGradient>'
         '<pattern id="dots" width="22" height="22" patternUnits="userSpaceOnUse"><circle cx="1" cy="1" r="1" fill="#ffffff" fill-opacity=".06"/></pattern></defs>\n',
         f'<rect width="{W}" height="{H}" rx="16" fill="url(#bg)"/><rect width="{W}" height="{H}" rx="16" fill="url(#dots)"/>'
         f'<rect width="{W}" height="{H}" rx="16" fill="url(#glow)"/>\n',
         f'<text x="48" y="86" font-family="{MONO}" font-size="56" font-weight="700" fill="url(#ink)" class="rise">'
         '<tspan fill="#5b6b8c">$ </tspan>par</text>\n']
    for i, (big, unit, note) in enumerate(stats):
        x = 48 + i * 278
        d = 0.35 + i * 0.18
        o.append(f'<g class="rise" style="animation-delay:{d:.2f}s"><rect x="{x}" y="118" width="258" height="104" rx="14" '
                 f'fill="#ffffff" fill-opacity=".05" stroke="#ffffff" stroke-opacity=".10"/>'
                 f'<text x="{x + 22}" y="174" font-size="44" font-weight="800" fill="url(#ink)">{escape(big)}</text>'
                 f'<text x="{x + 24}" y="204" font-size="14" fill="#c9d4ea"><tspan font-weight="700">{escape(unit)}</tspan>'
                 f'<tspan fill="#7f8db0"> · {escape(note)}</tspan></text></g>\n')
    o.append("</svg>\n")
    return "".join(o)


def terminal():
    lines = SAMPLE[:14]
    W, lh, top = 900, 22, 64
    H = top + lh * (len(lines) - 1) + 26
    o = [svg_open(W, H, "par map output in a terminal"),
         f'<rect width="{W}" height="{H}" rx="12" fill="#0d1117" stroke="#30363d"/>\n'
         f'<path d="M0 12 Q0 0 12 0 H{W - 12} Q{W} 0 {W} 12 V36 H0 Z" fill="#161b22"/>\n',
         '<circle cx="22" cy="18" r="6" fill="#ff5f57"/><circle cx="42" cy="18" r="6" fill="#febc2e"/>'
         '<circle cx="62" cy="18" r="6" fill="#28c840"/>\n',
         f'<text x="{W / 2}" y="23" font-size="12" text-anchor="middle" fill="#8b949e">8 logs · 1 tool call · '
         f'{next(r["tokens_par"] for r in DATA["tokens"] if r["logs"] == 8)} tokens</text>\n']
    for i, raw in enumerate(lines):
        y = top + i * lh
        s = escape(raw)
        if raw.startswith("$ "):
            body = f'<tspan fill="#7ee787">$</tspan><tspan fill="#e6edf3"> {escape(raw[2:])}</tspan>'
        elif raw.startswith("par "):
            body = f'<tspan fill="#79c0ff" font-weight="700">{s}</tspan>'
        elif raw.lstrip().startswith("x") and ":" in raw[:8]:
            body = f'<tspan fill="#d2a8ff">{s}</tspan>'
        elif raw.startswith("#"):
            head, _, rest = raw.partition(" ok ")
            body = (f'<tspan fill="#8b949e">{escape(head)}</tspan><tspan fill="#3fb950" font-weight="700"> ok </tspan>'
                    f'<tspan fill="#8b949e">{escape(rest)}</tspan>') if rest else f'<tspan fill="#8b949e">{s}</tspan>'
        elif "ERROR" in raw:
            body = f'<tspan fill="#ff7b72">{s}</tspan>'
        else:
            body = f'<tspan fill="#c9d1d9">{s}</tspan>'
        o.append(f'<text x="24" y="{y}" font-family="{MONO}" font-size="13.5" xml:space="preserve" class="fade" '
                 f'style="animation-delay:{0.15 + i * 0.09:.2f}s">{body}</text>\n')
    o.append("</svg>\n")
    return "".join(o)


def main():
    DOCS.mkdir(exist_ok=True)
    for old in DOCS.glob("bench-*.svg"):
        old.unlink()
    (DOCS / "hero.svg").write_text(hero(), encoding="utf-8")
    (DOCS / "terminal.svg").write_text(terminal(), encoding="utf-8")
    for name, t in THEMES.items():
        (DOCS / f"scaling-time-{name}.svg").write_text(time_chart(t), encoding="utf-8")
        (DOCS / f"scaling-tokens-{name}.svg").write_text(token_chart(t), encoding="utf-8")
    print("wrote", ", ".join(sorted(p.name for p in DOCS.glob("*.svg"))))


if __name__ == "__main__":
    main()
