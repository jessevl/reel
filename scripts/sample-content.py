#!/usr/bin/env python3
"""
sample-content.py — fills a development Reel with a sample household: series and films in every state (on disk,
downloading, wanted, failed, coming), progress for two people, history, a title that needs a match, drawn pictures
and a short playable clip as every file. No TMDB key, indexer or SABnzbd needed.

Development only: it signs in as the development owner (admin@reel.local / changeme, created by `make backend-dev`),
points the library at backend/data/sample-library and writes pictures straight into Reel's picture cache.

  python3 scripts/sample-content.py --clip /path/to/clip.webm      # a VP9 WebM (no audio is fine)
  python3 scripts/sample-content.py --remove                       # take the samples out again

Every sample title's poster starts with "reelsample-", which is how --remove finds them. The series are
invented, and the films are open or in the public domain. Remove the samples before using Reel for real.
"""
import argparse
import datetime as dt
import json
import os
import shutil
import sys
import urllib.error
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DATA = os.path.join(ROOT, "backend", "data")
LIBRARY = os.path.join(DATA, "sample-library")
IMAGES = os.path.join(DATA, "images")
SIZES = ["w92", "w154", "w185", "w300", "w342", "w500", "w780", "w1280", "original"]
TODAY = dt.date.today()
NOW = dt.datetime.now(dt.timezone.utc)


def stamp(t):
    return t.astimezone(dt.timezone.utc).strftime("%Y-%m-%d %H:%M:%S")


def day(offset):
    return (TODAY + dt.timedelta(days=offset)).isoformat()


class API:
    def __init__(self, base):
        self.base = base.rstrip("/")
        self.su = "Bearer " + self.call("POST", "/api/collections/_superusers/auth-with-password",
                                        {"identity": "admin@reel.local", "password": "changeme"})["token"]
        self.user = "Bearer " + self.call("POST", "/api/collections/users/auth-with-password",
                                          {"identity": "admin@reel.local", "password": "changeme"})["token"]

    def call(self, method, path, body=None, token=None):
        req = urllib.request.Request(self.base + path, method=method,
                                     data=json.dumps(body).encode() if body is not None else None,
                                     headers={"Content-Type": "application/json", **({"Authorization": token} if token else {})})
        try:
            with urllib.request.urlopen(req) as r:
                raw = r.read()
                return json.loads(raw) if raw else None
        except urllib.error.HTTPError as e:
            sys.exit(f"{method} {path}: {e.code} {e.read()[:400].decode(errors='replace')}")

    def create(self, collection, record):
        return self.call("POST", f"/api/collections/{collection}/records", record, self.su)

    def list(self, collection, filt=""):
        q = f"?perPage=500&filter={urllib.request.quote(filt)}" if filt else "?perPage=500"
        return self.call("GET", f"/api/collections/{collection}/records{q}", None, self.su)["items"]


# ---------------------------------------------------------------- pictures

def wrap(title, width=11):
    lines, cur = [], ""
    for w in title.split():
        if cur and len(cur) + 1 + len(w) > width:
            lines.append(cur)
            cur = w
        else:
            cur = (cur + " " + w).strip()
    lines.append(cur)
    return lines


def esc(s):
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


def _houses(xs, base, colours, window="#ffd98a"):
    """A row of gabled houses: (x, width, height) each, standing on the line base."""
    out = ""
    for i, (x, w, h) in enumerate(xs):
        out += f'<path d="M{x} {base}V{base - h}L{x + w / 2} {base - h - w * .45}L{x + w} {base - h}V{base}Z" fill="{colours[i % len(colours)]}"/>'
        for r in range(int(h // 60)):
            for c in (0.22, 0.58):
                lit = (i * 3 + r * 5 + int(c * 10)) % 3
                out += f'<rect x="{x + w * c:.0f}" y="{base - h + 18 + r * 58}" width="{w * .2:.0f}" height="26" fill="{window if lit else "#000"}" fill-opacity="{.9 if lit else .25}"/>'
    return out


def _hills(*layers):
    return "".join(f'<path d="M-400 {y}C-100 {y - a} 200 {y + a} 500 {y - a * .4}S1100 {y - a} 1400 {y + a * .3}V900H-400Z" fill="{c}"/>' for y, a, c in layers)


def _stars(n):
    return "".join(f'<circle cx="{(i * 197) % 1800 - 400}" cy="{(i * 83) % 330 - 60}" r="{1.2 + i % 3 * .7}" fill="#fff" fill-opacity="{.35 + i % 4 * .15:.2f}"/>' for i in range(n))


# One drawn scene per title, around x=500 on a 1000x600 stage, so the same scene fills a tall poster and a wide backdrop.
def scene(name):
    if name == "nightferry":
        lamps = "".join(f'<rect x="{372 + i * 34}" y="352" width="18" height="14" rx="3" fill="#ffe2a0"/>' for i in range(8))
        glints = "".join(f'<rect x="{380 + (i * 61) % 240}" y="{452 + i * 13}" width="{70 - i * 4}" height="3" rx="1.5" fill="#ffe2a0" fill-opacity="{.7 - i * .06:.2f}"/>' for i in range(10))
        return (_stars(60) + '<circle cx="590" cy="120" r="56" fill="#fdf3d8"/><circle cx="612" cy="106" r="50" fill="#16283f" fill-opacity=".35"/><rect x="-400" y="430" width="1800" height="500" fill="#0b1826"/>'
                '<rect x="395" y="300" width="190" height="40" fill="#dfe6ec"/><rect x="360" y="338" width="290" height="46" fill="#f4f1ea"/><rect x="520" y="248" width="40" height="54" fill="#d9593f"/>'
                '<path d="M310 384H700L664 440H340Z" fill="#c24a35"/>' + lamps + glints)
    if name == "papertown":
        folds = _houses([(250, 120, 150), (350, 130, 230), (470, 110, 180), (560, 150, 260), (690, 120, 160)], 480, ["#f3ead9", "#e2d3b8", "#fbf5ea", "#d5c2a2"], "#c96b4a")
        return '<circle cx="420" cy="140" r="64" fill="#f6dfb2"/><path d="M560 130l70-30-24 58-18-18z" fill="#fff"/>' + folds + '<path d="M-400 480H1400V900H-400Z" fill="#8d7a5e"/><path d="M-400 480L500 560L1400 480V900H-400Z" fill="#766549"/>'
    if name == "thebakery":
        stripes = "".join(f'<path d="M{330 + i * 34} 250h34l{(i - 5) * 3 + 6} 62h-40z" fill="{"#f6efe3" if i % 2 else "#c8553d"}"/><circle cx="{347 + i * 34 + (i - 5) * 3}" cy="312" r="18" fill="{"#f6efe3" if i % 2 else "#c8553d"}"/>' for i in range(10))
        loaves = "".join(f'<ellipse cx="{390 + i * 48}" cy="430" rx="24" ry="14" fill="#b9722f"/><path d="M{378 + i * 48} 426l8 8m4-11l8 8" stroke="#f1cf94" stroke-width="3"/>' for i in range(4))
        return ('<rect x="290" y="80" width="420" height="440" fill="#3d2a25"/><rect x="345" y="130" width="60" height="80" fill="#ffd98a"/><rect x="470" y="130" width="60" height="80" fill="#1d1412"/><rect x="595" y="130" width="60" height="80" fill="#ffd98a"/>'
                '<rect x="355" y="300" width="210" height="150" fill="#ffdf9c"/><rect x="590" y="300" width="80" height="220" fill="#6d4a3a"/><rect x="604" y="318" width="52" height="90" fill="#ffdf9c"/>' + loaves + stripes + '<rect x="-400" y="520" width="1800" height="400" fill="#231715"/>')
    if name == "slowpost":
        return (_hills((390, 60, "#5f8a6b"), (450, 50, "#47705a"), (510, 30, "#335445")) + '<circle cx="380" cy="130" r="50" fill="#fff3cf"/><rect x="490" y="350" width="20" height="200" fill="#4b3526"/>'
                '<path d="M430 270a50 50 0 0 1 50-50h90a50 50 0 0 1 50 50v90H430z" fill="#d4573f"/><path d="M430 270a50 50 0 0 1 100 0v90H430z" fill="#a83f2c"/><rect x="600" y="200" width="10" height="70" fill="#f4d58d"/><rect x="600" y="200" width="42" height="26" fill="#f4d58d"/>'
                '<path d="M300 210h84v54h-84z" fill="#fff" transform="rotate(-14 340 240)"/><path d="M300 210l42 32 42-32" fill="none" stroke="#b9a98e" stroke-width="4" transform="rotate(-14 340 240)"/>')
    if name == "tidewardens":
        bands = "".join(f'<path d="M{468 - i * 4} {230 + i * 56}h{64 + i * 8}l4 56h-{72 + i * 8}z" fill="{"#e9eef0" if i % 2 else "#c8503c"}"/>' for i in range(4))
        waves = "".join(f'<path d="M-400 {470 + i * 34}q50-{26 - i * 3} 100 0t100 0 100 0 100 0 100 0 100 0 100 0 100 0 100 0 100 0 100 0 100 0 100 0 100 0 100 0 100 0 100 0 100 0V900H-400Z" fill="{c}"/>' for i, c in enumerate(["#1f5561", "#184651", "#113640", "#0b262e"]))
        return _stars(30) + '<path d="M500 190L-300 40V250Z" fill="#fff3c4" fill-opacity=".28"/><path d="M500 190L1300 90V330Z" fill="#fff3c4" fill-opacity=".28"/><path d="M380 480q120-70 240 0z" fill="#2c2f33"/>' + bands + '<rect x="474" y="168" width="52" height="62" fill="#ffe9a6"/><path d="M462 168h76l-38-40z" fill="#2c2f33"/>' + waves
    if name == "lowsun":
        rays = "".join(f'<rect x="-400" y="{300 + i * 26}" width="1800" height="{4 + i * 2}" fill="#7a2c2a" fill-opacity=".5"/>' for i in range(5))
        return '<circle cx="500" cy="300" r="190" fill="#ffb454"/><circle cx="500" cy="300" r="150" fill="#ffcf7d"/>' + rays + _hills((440, 40, "#6b2a35"), (500, 30, "#451c29"), (550, 20, "#2a121c")) + '<path d="M494 430h12l6 52h-24z" fill="#1a0b12"/><circle cx="500" cy="420" r="10" fill="#1a0b12"/>'
    if name == "sintel":
        return _stars(24) + '<path d="M120 520L420 120L560 300L640 210L900 520Z" fill="#8b9bb0"/><path d="M420 120L352 212l44 22 26-28 36 34 22-40z" fill="#fff"/><path d="M640 210l-36 42 34 14 38-12z" fill="#fff"/>' + _hills((480, 40, "#4c5566"), (540, 24, "#2f3542")) + '<path d="M470 190q-70-60-150-30 50 8 70 40 40-8 80 8 40-26 90-22-30-30-90 4z" fill="#20232c"/><path d="M490 470h20l10 66h-40z" fill="#a43a2e"/><circle cx="500" cy="458" r="13" fill="#e8c9a8"/>'
    if name == "metropolis":
        towers = "".join(f'<path d="M{x} 640V{y + 60}h{w * .15:.0f}V{y + 25}h{w * .15:.0f}V{y}h{w * .4:.0f}v25h{w * .15:.0f}v35h{w * .15:.0f}V640Z" fill="{c}"/>' for x, y, w, c in [(220, 260, 120, "#5d5140"), (650, 230, 130, "#5d5140"), (330, 180, 120, "#463c2e"), (560, 160, 120, "#463c2e"), (430, 70, 140, "#2d261c")])
        lights = "".join(f'<rect x="{462 + (i % 3) * 30}" y="{160 + (i // 3) * 34}" width="14" height="18" fill="#f6d488" fill-opacity="{.9 if i % 4 else .3}"/>' for i in range(36))
        beams = "".join(f'<path d="M500 90L{x} -120h90z" fill="#f6d488" fill-opacity=".22"/>' for x in (60, 300, 620, 860))
        return beams + towers + lights
    if name == "bigbuckbunny":
        flowers = "".join(f'<circle cx="{(i * 131) % 1500 - 250}" cy="{500 + (i * 37) % 70}" r="6" fill="{"#ffd5e5" if i % 2 else "#fff2a8"}"/>' for i in range(26))
        return ('<circle cx="690" cy="120" r="60" fill="#fff5c9"/>' + _hills((420, 60, "#8cc06a"), (470, 40, "#6aa651")) + '<ellipse cx="500" cy="450" rx="100" ry="96" fill="#b9aea4"/><ellipse cx="500" cy="470" rx="62" ry="66" fill="#ddd4ca"/><circle cx="500" cy="320" r="66" fill="#b9aea4"/>'
                '<ellipse cx="466" cy="222" rx="19" ry="68" fill="#b9aea4" transform="rotate(-9 466 222)"/><ellipse cx="534" cy="222" rx="19" ry="68" fill="#b9aea4" transform="rotate(9 534 222)"/><circle cx="478" cy="312" r="7" fill="#2b2522"/><circle cx="522" cy="312" r="7" fill="#2b2522"/><ellipse cx="500" cy="338" rx="10" ry="7" fill="#d98c8c"/>'
                + _hills((540, 14, "#4d8a3f")) + flowers + '<path d="M610 250q30-40 44 0-14 34-44 0zm0 0q-30-40-44 0 14 34 44 0z" fill="#e79ac4"/>')
    if name == "nosferatu":
        return ('<circle cx="500" cy="210" r="130" fill="#e9e3cf"/><path d="M340 560V330h30v-30h24v30h30V250l38-70 38 70v60h40V220l30-56 30 56v130h40v210z" fill="#14171a"/><rect x="452" y="280" width="16" height="30" fill="#e0b45a"/><rect x="560" y="250" width="16" height="30" fill="#e0b45a"/>'
                '<path d="M380 130q18-22 34 0 16-22 34 0-18-6-34 12-16-18-34-12zm180-40q14-18 26 0 12-18 26 0-14-4-26 10-12-14-26-10z" fill="#14171a"/>' + _hills((540, 30, "#0c0e10")))
    if name == "tearsofsteel":
        return ('<circle cx="500" cy="190" r="110" fill="#b3402e" fill-opacity=".35"/><circle cx="500" cy="190" r="72" fill="none" stroke="#f08a62" stroke-width="10"/><circle cx="500" cy="190" r="30" fill="#ffd0a6"/>'
                + _houses([(200, 90, 200), (290, 80, 260), (370, 90, 220), (460, 80, 170), (540, 90, 250), (630, 80, 210), (710, 90, 240)], 500, ["#27333b", "#1d282f", "#32414a"], "#f08a62") + '<rect x="-400" y="500" width="1800" height="400" fill="#10181d"/>'
                + "".join(f'<rect x="{240 + (i * 97) % 500}" y="{520 + i * 10}" width="60" height="3" fill="#f08a62" fill-opacity=".5"/>' for i in range(8)))
    if name == "elephantsdream":
        def gear(x, y, r, c):
            teeth = "".join(f'<rect x="{x - r * .12:.0f}" y="{y - r * 1.2:.0f}" width="{r * .24:.0f}" height="{r * .4:.0f}" fill="{c}" transform="rotate({k * 30} {x} {y})"/>' for k in range(12))
            return teeth + f'<circle cx="{x}" cy="{y}" r="{r}" fill="{c}"/><circle cx="{x}" cy="{y}" r="{r * .55:.0f}" fill="#000" fill-opacity=".3"/><circle cx="{x}" cy="{y}" r="{r * .18:.0f}" fill="{c}"/>'
        return gear(390, 210, 110, "#b98a4d") + gear(600, 300, 130, "#7f6a52") + gear(420, 440, 80, "#d0a463") + '<path d="M-400 560H1400V900H-400Z" fill="#1d1a17"/><path d="M528 478h16l5 82h-26z" fill="#f2e6d0"/><circle cx="536" cy="464" r="13" fill="#f2e6d0"/>'
    if name == "cosmoslaundromat":
        wool = "".join(f'<circle cx="{x}" cy="{y}" r="30" fill="#f7f1e6"/>' for x, y in [(450, 390), (485, 372), (525, 372), (560, 392), (470, 420), (505, 425), (545, 420)])
        return '<g fill="none" stroke="#fff" stroke-opacity=".5" stroke-width="5"><ellipse cx="500" cy="170" rx="210" ry="60"/><ellipse cx="500" cy="170" rx="150" ry="40"/><ellipse cx="500" cy="170" rx="86" ry="20"/></g>' + _hills((450, 46, "#7ba05b"), (520, 30, "#557a42")) + '<path d="M462 430v60m24-56v60m40-60v60m24-64v60" stroke="#3a322c" stroke-width="10"/>' + wool + '<ellipse cx="586" cy="372" rx="26" ry="20" fill="#3a322c"/>'
    if name == "saltroad":
        return '<circle cx="610" cy="150" r="60" fill="#fff0c8"/>' + _hills((330, 40, "#c9b48a"), (370, 20, "#e8dcc2")) + '<path d="M486 372h28L760 760H240Z" fill="#5c5347"/><path d="M498 390h4l8 60h-16zm-6 90h16l12 80h-40z" fill="#f4e6c4"/>'
    if name == "livingdead":
        stones = "".join(f'<path d="M{x} 520v-{h}a{w / 2} {w / 2} 0 0 1 {w} 0v{h}z" fill="{c}"/>' for x, h, w, c in [(330, 90, 70, "#5a605c"), (460, 140, 90, "#727a75"), (600, 80, 70, "#5a605c")])
        return '<circle cx="500" cy="150" r="70" fill="#e8ead8"/>' + stones + '<path d="M430 520q-6-60 6-90l10 6 2-28 10 2 4 26 12-18 8 6-8 34 6 62z" fill="#a9b79a"/>' + _hills((530, 14, "#1d241f"))
    if name == "glasshouse":
        return ('<circle cx="380" cy="130" r="52" fill="#fff6d6"/><path d="M290 500V300L500 170L710 300V500Z" fill="#d9f0e4" fill-opacity=".55"/><path d="M360 500q-20-120 40-170 30 70 10 170zm110 0q-10-160 60-230 40 110 0 230zm130 0q0-90 40-130 40 60 10 130z" fill="#2f6b4c"/>'
                '<path d="M290 500V300L500 170L710 300V500M395 500V235M500 500V170M605 500V235M290 300H710M290 400H710" fill="none" stroke="#f4faf6" stroke-width="7"/><rect x="-400" y="500" width="1800" height="400" fill="#21402f"/>')
    return _stars(40) + _hills((430, 50, "#00000055"), (510, 30, "#00000077"))


def poster_svg(name, title, c1, c2):
    lines = wrap(title)
    text = "".join(f'<text x="34" y="{700 - (len(lines) - 1 - i) * 60}" font-size="56" font-weight="700" fill="#fff" '
                   f'font-family="Geist, Helvetica, Arial, sans-serif" letter-spacing="-1">{esc(l)}</text>' for i, l in enumerate(lines))
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 750" width="500" height="750">
<defs><linearGradient id="g" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="{c2}"/><stop offset="1" stop-color="{c1}"/></linearGradient>
<linearGradient id="s" x1="0" y1="0" x2="0" y2="1"><stop offset=".6" stop-color="#000" stop-opacity="0"/><stop offset="1" stop-color="#000" stop-opacity=".7"/></linearGradient></defs>
<rect width="500" height="750" fill="url(#g)"/><g transform="translate(-250 40)">{scene(name)}</g>
<rect width="500" height="750" fill="url(#s)"/>{text}</svg>'''


def wide_svg(name, c1, c2, seed):
    shift = 140 + (seed * 37) % 120
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1280 720" width="1280" height="720">
<defs><linearGradient id="g" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="{c2}"/><stop offset="1" stop-color="{c1}"/></linearGradient></defs>
<rect width="1280" height="720" fill="url(#g)"/><g transform="translate({shift} 60) scale(1.1)">{scene(name)}</g></svg>'''


def put_image(name, svg):
    for size in SIZES:
        d = os.path.join(IMAGES, size)
        os.makedirs(d, exist_ok=True)
        with open(os.path.join(d, name), "w") as f:
            f.write(svg)


# ---------------------------------------------------------------- the household

SERIES = [
    # slug, title, year, tmdb, network, genres, cert, rating, status, colours, following, seasons
    # seasons: list of (episodes, first air offset in days, days between episodes, "files" rule)
    dict(slug="nightferry", title="Night Ferry", year=2022, tmdb=9100001, network="North TV", genres=["Drama", "Thriller"], cert="16",
         rating=8.2, status="Returning Series", colours=("#2c4a6b", "#0c1626"), following=True,
         overview="A ferry crew on the last crossing of the day keeps finding passengers who are not on the list.",
         seasons=[(6, -1300, 7, "all"), (6, -930, 7, "all"), (6, -560, 7, "all"), (6, -33, 7, 3)], downloading=(4, 4)),
    dict(slug="papertown", title="Paper Town", year=2022, tmdb=9100002, network="Public Two", genres=["Drama", "Mystery", "Science Fiction"], cert="16",
         rating=8.4, status="Returning Series", colours=("#3a6175", "#0c1820"), following=True,
         overview="Two map makers discover that a town they invented to catch copycats has started to receive mail.",
         seasons=[(9, -1340, 7, "all"), (10, -300, 7, "all")]),
    dict(slug="thebakery", title="The Bakery", year=2022, tmdb=9100003, network="Public One", genres=["Drama", "Comedy"], cert="12",
         rating=8.1, status="Returning Series", colours=("#7d3535", "#1e0e0e"), following=True,
         overview="Three siblings inherit a bakery, a mountain of debt and a sourdough starter older than all of them.",
         seasons=[(8, -1200, 0, "all"), (10, -860, 0, "all"), (10, -500, 0, 0)]),
    dict(slug="slowpost", title="Slow Post", year=2023, tmdb=9100004, network="North TV", genres=["Comedy", "Drama"], cert="12",
         rating=8.0, status="Returning Series", colours=("#e0a878", "#6f8fa8"), following=True,
         overview="A retired postman delivers the letters he once kept back, forty years too late.",
         seasons=[(10, -1030, 7, "all"), (12, -400, 7, "all"), (10, -15, 7, 2)]),
    dict(slug="tidewardens", title="The Tide Wardens", year=2022, tmdb=9100005, network="Public Two", genres=["Science Fiction", "Drama"], cert="12",
         rating=8.3, status="Ended", colours=("#55507a", "#15131f"), following=False,
         overview="In a drowned city, a small crew keeps the sea gates working and the peace between the towers.",
         seasons=[(12, -1140, 7, "all"), (12, -210, 7, "all")]),
    dict(slug="lowsun", title="Low Sun", year=2025, tmdb=9100006, network="Public One", genres=["Science Fiction", "Drama"], cert="16",
         rating=8.0, status="Returning Series", colours=("#a34a35", "#2a1230"), following=True,
         overview="An astronomer on a remote island is the only one who notices that the days are getting longer.",
         seasons=[(9, -8, 7, 2)], new=True),
]

FILMS = [
    dict(slug="sintel", title="Sintel", year=2010, tmdb=45745, genres=["Animation", "Fantasy"], cert="12", rating=8.1,
         runtime=15, colours=("#a26a33", "#2a1a0e"), state="file", release=day(-620),
         overview="A lonely young woman searches the world for the baby dragon she once nursed back to health."),
    dict(slug="metropolis", title="Metropolis", year=1927, tmdb=19, genres=["Science Fiction", "Drama"], cert="12", rating=7.2,
         runtime=153, colours=("#7a2f2f", "#1a0b0b"), state="file", release=day(-390),
         overview="In a city of towers and tunnels, the son of its master falls in love with a prophet of the workers."),
    dict(slug="bigbuckbunny", title="Big Buck Bunny", year=2008, tmdb=10378, genres=["Animation", "Comedy"], cert="AL", rating=8.2,
         runtime=10, colours=("#2f6a88", "#0b1d27"), state="new", release=day(-360),
         overview="A good-natured rabbit has had enough of three bullying rodents and plans his revenge."),
    dict(slug="nosferatu", title="Nosferatu", year=1922, tmdb=653, genres=["Horror", "Fantasy"], cert="16", rating=7.6,
         runtime=94, colours=("#8a3a3a", "#220e0e"), state="file", release=day(-200),
         overview="A clerk travels to a castle in the mountains and brings something terrible back to his town."),
    dict(slug="tearsofsteel", title="Tears of Steel", year=2012, tmdb=133701, genres=["Science Fiction"], cert="16", rating=7.1,
         runtime=12, colours=("#8a4467", "#24111c"), state="downloading", release=day(-380),
         overview="A group of warriors and scientists in Amsterdam stages the past to save the world from robots."),
    dict(slug="elephantsdream", title="Elephants Dream", year=2006, tmdb=9761, genres=["Animation", "Science Fiction"], cert="16", rating=7.0,
         runtime=11, colours=("#7a6a4a", "#211c12"), state="failed", release=day(-330),
         overview="Two men explore an endless machine, and only one of them believes it is wonderful."),
    dict(slug="cosmoslaundromat", title="Cosmos Laundromat", year=2015, tmdb=358332, genres=["Animation", "Drama"], cert="", rating=0,
         runtime=0, colours=("#8a6a3a", "#22180c"), state="coming", release=day(33),
         overview="On a desolate island, a gloomy sheep meets a quirky salesman who offers him the gift of a lifetime."),
]


def run(base, clip):
    api = API(base)
    if not clip or not os.path.isfile(clip):
        sys.exit("--clip must point at a video file (a VP9 WebM plays in every browser)")
    if any(t["poster"].startswith("reelsample-") for t in api.list("titles")):
        sys.exit("Sample content is there already. Run with --remove first to start again.")
    tv, films = os.path.join(LIBRARY, "tv"), os.path.join(LIBRARY, "movies")
    os.makedirs(tv, exist_ok=True)
    os.makedirs(films, exist_ok=True)
    api.call("PUT", "/v1/settings", {"library.series_root": tv, "library.films_root": films}, api.user)
    profile = api.call("GET", "/v1/profiles", None, api.user)["profiles"][0]["id"]

    owner = api.list("users", 'email = "admin@reel.local"')[0]
    nina = next((u for u in api.list("users") if u["email"] == "nina@example.com"), None)
    if not nina:
        nina = api.call("POST", "/v1/people", {"name": "Nina", "email": "nina@example.com", "password": "changeme", "admin": False}, api.user)
    people = {"owner": owner["id"], "nina": nina["id"]}

    clip_name = os.path.basename(clip)
    media = {"Path": "", "FormatName": "matroska,webm", "Container": "webm", "Duration": 30 * 10**9, "Size": os.path.getsize(clip),
             "Bitrate": 900000, "Video": {"Index": 0, "Codec": "vp9", "Profile": "Profile 0", "PixFmt": "yuv420p", "Width": 1280, "Height": 720,
                                          "BitDepth": 8, "FPS": 25, "HDR": "", "Bitrate": 0},
             "Audio": [], "Subtitles": [], "Chapters": []}

    def place(path):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        if not os.path.exists(path):
            try:
                os.link(clip, path)
            except OSError:
                shutil.copyfile(clip, path)

    def history(title_id, event, message, episode_ids=None, days_ago=0.0):
        api.create("history", {"title_id": title_id, "episode_ids": episode_ids or [], "event": event, "message": message, "data": {},
                               "at": stamp(NOW - dt.timedelta(days=days_ago))})

    titles = {}
    for s in SERIES:
        c1, c2 = s["colours"]
        poster, backdrop = f"reelsample-{s['slug']}-poster.svg", f"reelsample-{s['slug']}-backdrop.svg"
        put_image(poster, poster_svg(s["slug"], s["title"], c1, c2))
        put_image(backdrop, wide_svg(s["slug"], c1, c2, 0))
        folder = f"{s['title']} ({s['year']}) [tmdbid-{s['tmdb']}]"
        next_air = ""
        t = api.create("titles", {
            "kind": "series", "tmdb_id": s["tmdb"], "title": s["title"], "original_title": s["title"], "original_language": "en",
            "sort_title": s["title"].lower().removeprefix("the "), "year": s["year"], "overview": s["overview"], "status": s["status"],
            "genres": s["genres"], "networks": [s["network"]], "runtime": 50, "certification": s["cert"], "rating": s["rating"],
            "votes": 1200, "poster": poster, "backdrop": backdrop, "first_air": day(s["seasons"][0][1]), "following": s["following"],
            "profile_id": profile, "folder": folder, "match": "matched", "aliases": [s["title"]], "added_by": owner["id"],
            "added_at": stamp(NOW - dt.timedelta(days=200)), "refreshed_at": stamp(NOW), "searched_at": stamp(NOW),
            "extra": {"cast": [], "creators": [], "trailer": "", "providers": [{"id": 0, "name": s["network"], "logo": ""}],
                      "providers_link": "", "recommendations": [], "collection": "", "type": "Scripted"}})
        titles[s["slug"]] = t
        eps = {}
        for n, (count, first, every, files) in enumerate(s["seasons"], 1):
            still = f"reelsample-{s['slug']}-s{n}.svg"
            put_image(still, wide_svg(s["slug"], c2, c1, n))
            api.create("seasons", {"title_id": t["id"], "number": n, "name": f"Season {n}", "air_date": day(first),
                                   "episode_count": count, "following": s["following"], "poster": poster})
            for e in range(1, count + 1):
                air_offset = first + (e - 1) * every
                air = day(air_offset)
                if air_offset > 0 and not next_air:
                    next_air = air
                has_file = air_offset <= 0 and (files == "all" or (isinstance(files, int) and e <= files))
                file_id = ""
                if has_file:
                    name = f"{s['title']} ({s['year']}) - S{n:02d}E{e:02d} - Episode {e} [WEBDL-1080p].webm"
                    path = os.path.join(tv, folder, f"Season {n:02d}", name)
                    place(path)
                    added = NOW - dt.timedelta(days=1 if s.get("new") else max(1, -air_offset - 1))
                    f = api.create("files", {"title_id": t["id"], "path": path, "size": 2_100_000_000, "quality": "WEBDL-1080p", "revision": 1,
                                             "release_group": "SAMPLE", "release_name": f"{s['title'].replace(' ', '.')}.S{n:02d}E{e:02d}.1080p.WEB-DL.DDP5.1.H.264-SAMPLE",
                                             "media_info": {**media, "Path": path}, "subtitles": [], "added_at": stamp(added),
                                             "probed_at": stamp(NOW), "subs_searched_at": stamp(NOW)})
                    file_id = f["id"]
                ep = api.create("episodes", {"title_id": t["id"], "season": n, "number": e, "name": f"Episode {e}",
                                             "overview": f"Episode {e} of season {n} of {s['title']}. Sample content.", "air_date": air,
                                             "runtime": 50, "still": still, "following": s["following"], "file_id": file_id})
                eps[(n, e)] = ep["id"]
        if next_air:
            api.call("PATCH", f"/api/collections/titles/records/{t['id']}", {"next_air": next_air}, api.su)
        t["eps"] = eps
        if "downloading" in s:
            n, e = s["downloading"]
            name = f"{s['title'].replace(' ', '.')}.S{n:02d}E{e:02d}.1080p.WEB-DL.DDP5.1.H.264-SAMPLE"
            api.create("grabs", {"title_id": t["id"], "episode_ids": [eps[(n, e)]], "release_name": name, "guid": "sample-" + s["slug"],
                                 "release": {}, "indexer_name": "Indexer A", "nzo_id": "SABnzbd_nzo_sample_" + s["slug"], "state": "downloading",
                                 "progress": 41, "size": 2_400_000_000, "eta_seconds": 380, "trigger": "rss", "grabbed_at": stamp(NOW - dt.timedelta(minutes=12)),
                                 "quality": "WEBDL-1080p"})
            history(t["id"], "grabbed", f"{name} sent to SABnzbd from Indexer A", [eps[(n, e)]], 0.01)
        history(t["id"], "added", f"{s['title']} ({s['year']}) added to the library", days_ago=200)

    for fm in FILMS:
        c1, c2 = fm["colours"]
        poster, backdrop = f"reelsample-{fm['slug']}-poster.svg", f"reelsample-{fm['slug']}-backdrop.svg"
        put_image(poster, poster_svg(fm["slug"], fm["title"], c1, c2))
        put_image(backdrop, wide_svg(fm["slug"], c1, c2, 1))
        folder = f"{fm['title'].replace(':', ' -')} ({fm['year']}) [tmdbid-{fm['tmdb']}]"
        t = api.create("titles", {
            "kind": "film", "tmdb_id": fm["tmdb"], "title": fm["title"], "original_title": fm["title"], "original_language": "en",
            "sort_title": fm["title"].lower().removeprefix("the "), "year": fm["year"], "overview": fm["overview"],
            "status": "Released" if fm["state"] != "coming" else "Post Production", "genres": fm["genres"], "networks": [],
            "runtime": fm["runtime"], "certification": fm["cert"], "rating": fm["rating"], "votes": 900, "poster": poster,
            "backdrop": backdrop, "release_date": fm["release"], "digital_release": fm["release"] if fm["state"] != "coming" else "",
            "following": True, "profile_id": profile, "folder": folder, "match": "matched", "aliases": [fm["title"]],
            "added_by": owner["id"], "added_at": stamp(NOW - dt.timedelta(days=60)), "refreshed_at": stamp(NOW), "searched_at": stamp(NOW),
            "extra": {"cast": [], "creators": [], "trailer": "", "providers": [], "providers_link": "", "recommendations": [], "collection": "", "type": ""}})
        titles[fm["slug"]] = t
        if fm["state"] in ("file", "new"):
            path = os.path.join(films, folder, f"{fm['title'].replace(':', ' -')} ({fm['year']}) [WEBDL-1080p].webm")
            place(path)
            added = NOW - dt.timedelta(days=2 if fm["state"] == "new" else 40)
            f = api.create("files", {"title_id": t["id"], "path": path, "size": 9_800_000_000, "quality": "WEBDL-1080p", "revision": 1,
                                     "release_group": "SAMPLE", "release_name": f"{fm['title'].replace(' ', '.')}.{fm['year']}.1080p.WEB-DL.DDP5.1.H.264-SAMPLE",
                                     "media_info": {**media, "Path": path}, "subtitles": [], "added_at": stamp(added),
                                     "probed_at": stamp(NOW), "subs_searched_at": stamp(NOW)})
            t["file"] = f["id"]
            history(t["id"], "imported", f"{fm['title']} ({fm['year']}) imported in WEBDL-1080p", days_ago=2 if fm["state"] == "new" else 40)
        elif fm["state"] == "downloading":
            name = f"{fm['title'].replace(' ', '.')}.{fm['year']}.1080p.WEB-DL.DDP5.1.H.264-SAMPLE"
            api.create("grabs", {"title_id": t["id"], "episode_ids": [], "release_name": name, "guid": "sample-" + fm["slug"], "release": {},
                                 "indexer_name": "Indexer B", "nzo_id": "SABnzbd_nzo_sample_" + fm["slug"], "state": "downloading", "progress": 64,
                                 "size": 8_900_000_000, "eta_seconds": 190, "trigger": "search", "grabbed_at": stamp(NOW - dt.timedelta(minutes=25)),
                                 "quality": "WEBDL-1080p"})
            history(t["id"], "grabbed", f"{name} sent to SABnzbd from Indexer B", days_ago=0.02)
        elif fm["state"] == "failed":
            name = f"{fm['title'].replace(' ', '.')}.{fm['year']}.1080p.BluRay.x264-SPARKS"
            for i in range(3):
                api.create("grabs", {"title_id": t["id"], "episode_ids": [], "release_name": name + (f".{i}" if i else ""), "guid": f"sample-{fm['slug']}-{i}",
                                     "release": {}, "indexer_name": "Indexer A", "nzo_id": f"SABnzbd_nzo_sample_{fm['slug']}_{i}", "state": "failed",
                                     "progress": 100, "size": 14_000_000_000, "error": "Parts of the download are missing from Usenet.", "trigger": "search",
                                     "grabbed_at": stamp(NOW - dt.timedelta(hours=10 - i * 3)), "finished_at": stamp(NOW - dt.timedelta(hours=9 - i * 3)),
                                     "quality": "Bluray-1080p"})
                api.create("blocklist", {"title_id": t["id"], "guid": f"sample-{fm['slug']}-{i}", "release_name": name + (f".{i}" if i else ""),
                                         "indexer_name": "Indexer A", "reason": "Parts of the download are missing from Usenet.", "at": stamp(NOW - dt.timedelta(hours=9 - i * 3))})
            history(t["id"], "failed", f"{name} failed: Parts of the download are missing from Usenet.", days_ago=0.3)

    # Needs a match: a folder Reel could not tell for sure.
    lantern = os.path.join(tv, "Lantern.Street.Complete")
    place(os.path.join(lantern, "Lantern.Street.S01E01.720p.x264.webm"))
    api.create("titles", {"kind": "series", "tmdb_id": 0, "title": "Lantern Street", "sort_title": "lantern street", "year": 2010, "folder": "Lantern.Street.Complete",
                          "match": "needs_match", "profile_id": profile, "added_at": stamp(NOW - dt.timedelta(days=3)), "genres": [], "networks": [],
                          "aliases": [], "extra": {}, "poster": "",
                          "match_guesses": [{"tmdb_id": 9100011, "kind": "series", "title": "Lantern Street", "year": 2010, "poster": "", "rating": 8.5},
                                            {"tmdb_id": 9100012, "kind": "series", "title": "Lantern Street Stories", "year": 1984, "poster": "", "rating": 8.0}]})

    # Progress: the owner is in the middle of Paper Town and Sintel, and finished Night Ferry S4E2 (so S4E3 is next);
    # Nina finished The Bakery S1E3 and is halfway through Big Buck Bunny.
    def progress(user, slug, ep, position, duration, finished, hours_ago):
        t = titles[slug]
        api.create("progress", {"user_id": people[user], "title_id": t["id"], "episode_id": t["eps"][ep] if ep else "", "position": position,
                                "duration": duration, "finished": finished, "plays": 1 if finished else 0, "device": "Chrome on Mac",
                                "updated_at": stamp(NOW - dt.timedelta(hours=hours_ago)), "finished_at": stamp(NOW - dt.timedelta(hours=hours_ago)) if finished else ""})

    for e in range(1, 7):
        for n in (1, 2, 3):
            progress("owner", "nightferry", (n, e), 0, 3000, True, 400 - n * 30 - e)
    progress("owner", "nightferry", (4, 1), 0, 3000, True, 30)
    progress("owner", "nightferry", (4, 2), 0, 3000, True, 20)
    progress("owner", "papertown", (2, 7), 1130, 2700, False, 3)
    progress("owner", "sintel", None, 5700, 10020, False, 26)
    for e in (1, 2, 3):
        progress("nina", "thebakery", (1, e), 0, 1800, True, 48 - e)
    progress("nina", "bigbuckbunny", None, 2400, 5100, False, 5)
    progress("nina", "papertown", (1, 4), 900, 3200, False, 70)

    # A watchlist for each person.
    for user, slug, kind, tmdb, title, year, c1, c2 in [("owner", "saltroad", "series", 9100021, "Salt Road", 2024, "#5a6935", "#181c0d"),
                                                  ("owner", "livingdead", "film", 10331, "Night of the Living Dead", 1968, "#46607e", "#101826"),
                                                  ("nina", "glasshouse", "series", 9100022, "The Glasshouse", 2023, "#5c5c5c", "#141414")]:
        poster = f"reelsample-wl{tmdb}-poster.svg"
        put_image(poster, poster_svg(slug, title, c1, c2))
        api.create("watchlist", {"user_id": people[user], "kind": kind, "tmdb_id": tmdb, "title": title, "year": year, "poster": poster,
                                 "source": "manual", "added_at": stamp(NOW)})
    print(f"Sample content added: {len(SERIES)} series, {len(FILMS)} films, a folder that needs a match, progress for "
          f"admin@reel.local and nina@example.com (password changeme).")


def remove(base):
    api = API(base)
    gone = 0
    for t in api.list("titles"):
        if t["poster"].startswith("reelsample-") or t["folder"] == "Lantern.Street.Complete":
            api.call("DELETE", f"/api/collections/titles/records/{t['id']}", None, api.su)
            gone += 1
    for w in api.list("watchlist"):
        if w["poster"].startswith("reelsample-"):
            api.call("DELETE", f"/api/collections/watchlist/records/{w['id']}", None, api.su)
    for size in SIZES:
        d = os.path.join(IMAGES, size)
        for name in os.listdir(d) if os.path.isdir(d) else []:
            if name.startswith("reelsample-"):
                os.remove(os.path.join(d, name))
    print(f"Removed {gone} sample titles. The sample files in {LIBRARY} are left for you to delete.")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--url", default="http://localhost:3014")
    p.add_argument("--clip", help="a video file to use for every episode and film")
    p.add_argument("--remove", action="store_true")
    a = p.parse_args()
    remove(a.url) if a.remove else run(a.url, a.clip)
