#!/usr/bin/env python3
"""Pembangkit diagram draw.io Eventbemhim: G2.1, G3.1-G3.4, G4.1, L.1.

Menulis mxfile XML tidak terkompresi ke docs/diagrams/<kode>.drawio lalu memeriksa
aturan huruf PLAN.md §10.4: fontSize x (397 / lebar kanvas px) >= 8 pt, dengan lebar
kanvas = lebar bounding box + 2 x border ekspor (-b 16). Hanya pustaka standar.

Pemakaian (dari root repo):
    python3 docs/diagrams/tools/gen_diagrams.py          # tulis .drawio + cek huruf
    python3 docs/diagrams/tools/gen_diagrams.py --check  # cek saja, tanpa menulis

Berkas .drawio tetap sumber yang bisa disunting di draw.io; skrip ini hanya titik awal
yang bisa diulang. Bila .drawio disunting manual, jangan jalankan ulang skrip ini tanpa
memindahkan suntingan ke sini.
"""
import os
import sys
from xml.sax.saxutils import escape

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.normpath(os.path.join(HERE, ".."))
BORDER = 16  # sama dengan opsi ekspor -b 16
MIN_PT = 8.0
TEXT_WIDTH_PT = 397.0  # lebar teks A4 dengan margin 4 cm + 3 cm

FS = 21  # ukuran huruf minimum di semua diagram (lebar kanvas <= 1000 px)

# Palet ramah cetak: isian terang, garis gelap.
TEAL, TEAL_L = "#0A6370", "#E3F1F2"
PURP, PURP_L = "#5B3F8C", "#EEE8F6"
ORAN, ORAN_L = "#A35200", "#FBEBDC"
GRAY, GRAY_L = "#4A4A4A", "#F2F2F2"
GREEN, GREEN_L = "#2E6B30", "#E5F2E5"
BLUE, BLUE_L = "#1F4E8C", "#E4ECF7"
RED = "#9B2C2C"
WHITE = "#FFFFFF"

BASE = "fontFamily=Helvetica;fontColor=#1A1A1A;html=1;whiteSpace=wrap;"


class Diagram:
    def __init__(self, code, title):
        self.code = code
        self.title = title
        self.cells = []
        self.n = 1

    def nid(self):
        self.n += 1
        return "%s-%d" % (self.code.replace(".", "-"), self.n)

    # ---- simpul ---------------------------------------------------------
    def vertex(self, x, y, w, h, value, style, fs=FS):
        i = self.nid()
        self.cells.append(dict(kind="v", id=i, value=value,
                               style="%s%s;fontSize=%d;" % (BASE, style, fs),
                               x=x, y=y, w=w, h=h, fs=fs))
        return i

    def box(self, x, y, w, h, value, fill=GRAY_L, stroke=GRAY, fs=FS, bold=False,
            align="center", valign="middle", extra="", rounded=1, dashed=False):
        st = ("rounded=%d;arcSize=8;fillColor=%s;strokeColor=%s;strokeWidth=2;align=%s;"
              "verticalAlign=%s;spacing=6" % (rounded, fill, stroke, align, valign))
        if bold:
            st += ";fontStyle=1"
        if dashed:
            st += ";dashed=1;dashPattern=8 4"
        if extra:
            st += ";" + extra
        return self.vertex(x, y, w, h, value, st, fs)

    def text(self, x, y, w, h, value, fs=FS, align="left", valign="top", extra=""):
        st = ("text;align=%s;verticalAlign=%s;spacing=2;strokeColor=none;fillColor=none"
              % (align, valign))
        if extra:
            st += ";" + extra
        return self.vertex(x, y, w, h, value, st, fs)

    def cyl(self, x, y, w, h, value, fill=GRAY_L, stroke=GRAY, fs=FS):
        st = ("shape=cylinder3;boundedLbl=1;backgroundOutline=1;size=10;fillColor=%s;"
              "strokeColor=%s;strokeWidth=2;spacing=4" % (fill, stroke))
        return self.vertex(x, y, w, h, value, st, fs)

    def badge(self, x, y, label, fill=ORAN_L, stroke=ORAN, w=52, h=32, fs=FS):
        return self.box(x, y, w, h, "<b>%s</b>" % label, fill=fill, stroke=stroke, fs=fs,
                        extra="arcSize=40;spacing=0")

    # ---- garis ----------------------------------------------------------
    def edge(self, s=None, t=None, value="", color=GRAY, fs=FS, pts=None, sp=None, tp=None,
             dashed=False, end="block", start="none", width=2, exit=None, entry=None,
             straight=False, badge=False, extra=""):
        i = self.nid()
        st = ("edgeStyle=%s;rounded=0;html=1;strokeColor=%s;strokeWidth=%d;endArrow=%s;"
              "endFill=%d;startArrow=%s;startFill=%d;fontColor=#1A1A1A;fontFamily=Helvetica;"
              "labelBackgroundColor=#FFFFFF"
              % ("none" if straight else "orthogonalEdgeStyle", color, width, end,
                 0 if end in ("open", "none", "ERmany", "ERone", "ERzeroToOne", "ERmandOne") else 1,
                 start, 0 if start in ("open", "none", "ERmany", "ERone", "ERzeroToOne", "ERmandOne") else 1))
        if dashed:
            st += ";dashed=1;dashPattern=8 4"
        if exit:
            st += ";exitX=%s;exitY=%s;exitDx=0;exitDy=0" % exit
        if entry:
            st += ";entryX=%s;entryY=%s;entryDx=0;entryDy=0" % entry
        if badge:
            st += ";labelBackgroundColor=%s;labelBorderColor=%s;fontStyle=1;spacing=3" % (ORAN_L, ORAN)
        if extra:
            st += ";" + extra
        st += ";fontSize=%d;" % fs
        self.cells.append(dict(kind="e", id=i, value=value, style=st, s=s, t=t,
                               pts=pts or [], sp=sp, tp=tp, fs=fs))
        return i

    def line(self, x1, y1, x2, y2, color=GRAY, dashed=False, width=2, end="none"):
        return self.edge(sp=(x1, y1), tp=(x2, y2), color=color, dashed=dashed, width=width,
                         end=end, straight=True)

    # ---- keluaran -------------------------------------------------------
    def bbox(self):
        xs, ys, xe, ye = [], [], [], []
        for c in self.cells:
            if c["kind"] == "v":
                xs.append(c["x"]); ys.append(c["y"])
                xe.append(c["x"] + c["w"]); ye.append(c["y"] + c["h"])
            else:
                pts = list(c["pts"])
                if c["sp"]:
                    pts.append(c["sp"])
                if c["tp"]:
                    pts.append(c["tp"])
                for (px, py) in pts:
                    xs.append(px); xe.append(px); ys.append(py); ye.append(py)
        return min(xs), min(ys), max(xe), max(ye)

    def font_check(self):
        x0, y0, x1, y1 = self.bbox()
        width = (x1 - x0) + 2 * BORDER
        fonts = [c["fs"] for c in self.cells if c["value"]]
        min_fs = min(fonts)
        pt = min_fs * TEXT_WIDTH_PT / width
        return dict(width=width, height=(y1 - y0) + 2 * BORDER, min_fs=min_fs,
                    min_pt=round(pt, 2), ok=pt >= MIN_PT)

    def xml(self):
        x0, y0, x1, y1 = self.bbox()
        out = ['<?xml version="1.0" encoding="UTF-8"?>',
               '<mxfile host="drawio" agent="eventbemhim gen_diagrams.py" compressed="false" version="24.0.0">',
               '  <diagram id="%s" name="%s">' % (self.code.replace(".", "-"), escape(self.title, {'"': "&quot;"})),
               '    <mxGraphModel dx="0" dy="0" grid="1" gridSize="10" guides="1" tooltips="1" connect="1" '
               'arrows="1" fold="1" page="0" pageScale="1" pageWidth="%d" pageHeight="%d" math="0" shadow="0">'
               % (int(x1 - x0) + 40, int(y1 - y0) + 40),
               '      <root>',
               '        <mxCell id="0"/>',
               '        <mxCell id="1" parent="0"/>']
        q = lambda s: escape(s, {'"': "&quot;"})
        for c in self.cells:
            if c["kind"] == "v":
                out.append('        <mxCell id="%s" value="%s" style="%s" vertex="1" parent="1">'
                           % (c["id"], q(c["value"]), q(c["style"])))
                out.append('          <mxGeometry x="%g" y="%g" width="%g" height="%g" as="geometry"/>'
                           % (c["x"], c["y"], c["w"], c["h"]))
                out.append('        </mxCell>')
            else:
                attrs = ""
                if c["s"]:
                    attrs += ' source="%s"' % c["s"]
                if c["t"]:
                    attrs += ' target="%s"' % c["t"]
                out.append('        <mxCell id="%s" value="%s" style="%s" edge="1" parent="1"%s>'
                           % (c["id"], q(c["value"]), q(c["style"]), attrs))
                out.append('          <mxGeometry relative="1" as="geometry">')
                if c["sp"]:
                    out.append('            <mxPoint x="%g" y="%g" as="sourcePoint"/>' % c["sp"])
                if c["tp"]:
                    out.append('            <mxPoint x="%g" y="%g" as="targetPoint"/>' % c["tp"])
                if c["pts"]:
                    out.append('            <Array as="points">')
                    for p in c["pts"]:
                        out.append('              <mxPoint x="%g" y="%g"/>' % p)
                    out.append('            </Array>')
                out.append('          </mxGeometry>')
                out.append('        </mxCell>')
        out += ['      </root>', '    </mxGraphModel>', '  </diagram>', '</mxfile>', '']
        return "\n".join(out)


def tw(s, fs=FS):
    """Perkiraan lebar teks satu baris (Helvetica, rata-rata 0,53 em)."""
    return int(len(s) * fs * 0.53) + 16


# =========================================================================
# G2.1 BPMN as-is
# =========================================================================
def g21():
    d = Diagram("G2.1", "G2.1 BPMN as-is penyelenggaraan event")
    LW = 242
    lanes = ["Peserta", "Panitia", "Bendahara", "Sekretaris"]
    H_END = 1290
    d.box(0, 0, 4 * LW, 46, "<b>Penyelenggaraan event BEM/HIMA saat ini (as-is)</b>",
          fill=GRAY_L, stroke=GRAY, rounded=0, fs=22)
    for i, name in enumerate(lanes):
        d.box(i * LW, 46, LW, H_END - 46, "", fill=WHITE, stroke=GRAY, rounded=0)
        d.box(i * LW, 46, LW, 50, "<b>%s</b>" % name, fill=BLUE_L, stroke=GRAY, rounded=0, fs=22)

    def cx(lane):
        return lane * LW + LW / 2

    def task(lane, y, label, h=84):
        return d.box(lane * LW + 18, y, LW - 36, h, label, fill=WHITE, stroke=BLUE, extra="arcSize=14")

    s = d.vertex(cx(1) - 22, 112, 44, 44, "",
                 "ellipse;aspect=fixed;fillColor=#FFFFFF;strokeColor=%s;strokeWidth=3" % GREEN)
    d.text(cx(1) + 30, 118, 90, 32, "Mulai")
    t1 = task(1, 182, "Bagikan tautan Google Form di grup WhatsApp")
    t2 = task(0, 182, "Isi Google Form, lalu transfer manual")
    t3 = task(0, 300, "Kirim bukti transfer lewat WhatsApp (asumsi)")
    t4 = task(2, 300, "Cocokkan mutasi rekening dengan isian form")
    g1 = d.vertex(cx(2) - 34, 418, 68, 68, "<b>X</b>",
                  "rhombus;fillColor=#FFFFFF;strokeColor=%s;strokeWidth=2" % GRAY)
    d.text(cx(2) + 40, 434, 90, 32, "Cocok?")
    t5 = task(2, 520, "Catat lunas di spreadsheet keuangan")
    t6 = task(1, 638, "Hari H: catat hadir di grup WhatsApp atau daftar tulis", h=110)
    t7 = task(3, 638, "Salin nama hadir ke templat sertifikat satu per satu", h=110)
    t8 = task(3, 782, "Kirim sertifikat lewat WhatsApp atau email")
    e = d.vertex(cx(3) - 22, 898, 44, 44, "",
                 "ellipse;aspect=fixed;fillColor=#FFFFFF;strokeColor=%s;strokeWidth=5" % RED)
    d.text(cx(3) + 30, 904, 90, 32, "Selesai")

    d.edge(s, t1, exit=(0.5, 1), entry=(0.5, 0))
    d.edge(t1, t2, exit=(0, 0.5), entry=(1, 0.5))
    d.edge(t2, t3, exit=(0.5, 1), entry=(0.5, 0))
    d.edge(t3, t4, exit=(1, 0.5), entry=(0, 0.5))
    d.edge(t4, g1, exit=(0.5, 1), entry=(0.5, 0))
    d.edge(g1, t3, value="tidak, tanya ulang", exit=(0, 0.5), entry=(0.5, 1))
    d.edge(g1, t5, value="ya", exit=(0.5, 1), entry=(0.5, 0))
    d.edge(t5, t6, exit=(0, 0.5), entry=(0.5, 0))
    d.edge(t6, t7, exit=(1, 0.5), entry=(0, 0.5))
    d.edge(t7, t8, exit=(0.5, 1), entry=(0.5, 0))
    d.edge(t8, e, exit=(0.5, 1), entry=(0.5, 0))

    # Silo data: satu penyimpanan per pihak, tidak saling terhubung.
    y_silo = 962
    d.text(0, y_silo, 4 * LW, 30, "<b>Silo data per pihak (tidak saling terhubung)</b>", align="center",
           extra="fillColor=#FFFFFF")
    stores = ["Riwayat chat WhatsApp", "Respons Google Form", "Spreadsheet keuangan",
              "Templat dan berkas sertifikat"]
    for i, name in enumerate(stores):
        d.cyl(i * LW + 18, y_silo + 36, LW - 36, 96, name)
    # tinggi lajur menutup baris penyimpanan
    lane_h = y_silo + 36 + 96 + 18 - 46
    for c in d.cells:
        if c["kind"] == "v" and c["h"] == H_END - 46:
            c["h"] = lane_h
    return d


# =========================================================================
# G3.1 Blueprint 4 domain EA + layer + L1-L4
# =========================================================================
def g31():
    d = Diagram("G3.1", "G3.1 Blueprint arsitektur integrasi")
    W = 968
    C = [200, 415, 630]  # kolom utama, lebar 170
    CW = 170
    EX, EW = 836, 132    # kolom eksternal

    def band(y, h, name):
        d.box(0, y, W, h, "", fill="#FAFAFA", stroke="#B5B5B5", rounded=0)
        d.box(0, y, 44, h, "<b>%s</b>" % name, fill=TEAL, stroke=TEAL, rounded=0,
              extra="horizontal=0;fontColor=#FFFFFF")

    def layer(y, h, name):
        d.text(52, y, 140, h, "<b>%s</b>" % name, valign="middle")

    # Bisnis
    band(0, 168, "Bisnis")
    layer(10, 70, "Proses")
    steps = ["Daftar + consent", "Bayar", "Tiket terbit", "Pindai, hadir", "Sertifikat"]
    for k, s in enumerate(steps):
        d.vertex(200 + k * 152, 14, 156, 66, s,
                 "shape=step;perimeter=stepPerimeter;fixedSize=1;size=18;fillColor=%s;strokeColor=%s;"
                 "strokeWidth=2;spacing=2;spacingLeft=14" % (TEAL_L, TEAL))
    d.badge(200, 102, "L4")
    d.text(262, 96, 700, 60, "Proses bisnis lintas sistem: koreografi event + proyeksi status",
           valign="middle")

    # Aplikasi: Presentation, API Gateway, Business Logic
    band(178, 412, "Aplikasi")
    layer(190, 84, "Presentation")
    scanner = d.box(C[0], 190, CW, 84, "UI scanner (milik mitra)", fill=PURP_L, stroke=PURP)
    spa = d.box(C[1], 190, C[2] + CW - C[1], 84,
                "SPA React: peserta, panitia, admin<br>+ widget pemindaian", fill=TEAL_L, stroke=TEAL)
    d.badge(C[2] + CW - 40, 176, "L3")
    layer(310, 60, "API Gateway")
    gw = d.box(C[0], 310, C[2] + CW - C[0], 60,
               "<b>gateway</b> nginx:  /  ·  /api/  ·  /absensi/", fill=GRAY_L, stroke=GRAY)
    layer(416, 160, "Business Logic")
    absensi = d.box(C[0], 416, CW, 160, "<b>absensi</b> (Go)<br>sistem mitra, API key",
                    fill=PURP_L, stroke=PURP)
    worker = d.box(C[1], 416, CW, 160, "<b>worker</b> (Go)<br>relay outbox, tiket, sertifikat, notifikasi",
                   fill=TEAL_L, stroke=TEAL)
    api = d.box(C[2], 416, CW, 160, "<b>api</b> (Go)<br>9 bounded context, REST + SSE",
                fill=TEAL_L, stroke=TEAL)
    ext = d.box(EX, 300, EW, 286, "<b>Eksternal</b>", fill=WHITE, stroke=ORAN, valign="top",
                dashed=True)
    d.box(EX + 8, 340, EW - 16, 66, "Tripay sandbox", fill=ORAN_L, stroke=ORAN)
    d.box(EX + 8, 420, EW - 16, 66, "Google OIDC", fill=ORAN_L, stroke=ORAN)
    d.box(EX + 8, 500, EW - 16, 66, "SMTP", fill=ORAN_L, stroke=ORAN)

    # Data: Data Access, Data Storage
    band(600, 278, "Data")
    layer(614, 66, "Data Access")
    pgx_m = d.box(C[0], 614, CW, 66, "pgx (absensi)", fill=WHITE, stroke=PURP)
    amqp = d.box(C[1] + 40, 614, CW - 40, 66, "amqp091", fill=WHITE, stroke=GRAY)
    pgx_i = d.box(C[2], 614, CW, 66, "pgx (api, worker)", fill=WHITE, stroke=TEAL)
    layer(740, 124, "Data Storage")
    db_m = d.cyl(C[0], 740, CW, 124, "PostgreSQL absensi (mitra)", fill=PURP_L, stroke=PURP)
    mq = d.cyl(C[1], 740, CW, 124, "RabbitMQ quorum + DLQ", fill=GRAY_L, stroke=GRAY)
    db_i = d.cyl(C[2], 740, CW, 124, "PostgreSQL eventbem + outbox", fill=TEAL_L, stroke=TEAL)

    # Teknologi
    band(888, 120, "Teknologi")
    layer(898, 100, "Platform")
    d.box(C[0], 899, 380, 98, "Docker Compose: 8 layanan, 5 jaringan, 1 port publik",
          fill=WHITE, stroke=GRAY)
    d.box(596, 899, 372, 98, "Cloudflare → nginx existing (TLS) → gateway", fill=WHITE, stroke=GRAY)

    # Garis
    d.edge(scanner, gw, exit=(0.5, 1), entry=((C[0] + CW / 2 - C[0]) / 600.0, 0))
    spa_cx = (C[1] + C[2] + CW) / 2.0
    d.edge(spa, gw, exit=(0.5, 1), entry=((spa_cx - C[0]) / 600.0, 0))
    d.edge(gw, absensi, exit=((C[0] + CW / 2 - C[0]) / 600.0, 1), entry=(0.5, 0))
    d.edge(gw, api, exit=((C[2] + CW / 2 - C[0]) / 600.0, 1), entry=(0.5, 0))
    d.edge(worker, absensi, value="L2", exit=(0, 0.35), entry=(1, 0.35), color=PURP, badge=True)
    d.edge(absensi, api, value="L2", exit=(0.8, 0), entry=(0.2, 0), color=PURP, badge=True,
           pts=[(C[0] + 0.8 * CW, 393), (C[2] + 0.2 * CW, 393)])
    d.edge(api, ext, value="L2", exit=(1, 0.3), entry=(0, (416 + 0.3 * 160 - 300) / 286.0),
           color=ORAN, badge=True)
    d.edge(worker, amqp, exit=(0.62, 1), entry=(0.5, 0))
    d.edge(worker, pgx_i, exit=(0.2, 1), entry=(0.12, 0),
           pts=[(C[1] + 0.2 * CW, 596), (C[2] + 0.12 * CW, 596)])
    d.edge(api, pgx_i, exit=(0.5, 1), entry=(0.5, 0))
    d.edge(absensi, pgx_m, exit=(0.5, 1), entry=(0.5, 0))
    d.edge(pgx_m, db_m, exit=(0.5, 1), entry=(0.5, 0))
    d.edge(amqp, mq, value="L2", exit=(0.5, 1), entry=((C[1] + 40 + (CW - 40) / 2.0 - C[1]) / CW, 0),
           badge=True)
    d.edge(pgx_i, db_i, value="L1", exit=(0.5, 1), entry=(0.5, 0), color=TEAL, badge=True)

    # Legenda level integrasi (P5)
    leg = [("L1", "Data: DB bersama hanya di dalam sistem inti (api + worker) + outbox"),
           ("L2", "Aplikasi: REST, webhook bertanda tangan, RabbitMQ"),
           ("L3", "Presentasi: widget pemindaian (sumber: Absensi) di panel"),
           ("L4", "Proses: alur bayar sampai sertifikat lintas sistem")]
    for k, (lv, txt) in enumerate(leg):
        y = 1026 + k * 44
        d.badge(52, y, lv)
        d.text(114, y - 2, 854, 36, txt, valign="middle")
    return d


# =========================================================================
# G3.2 Context map + ACL
# =========================================================================
def g32():
    d = Diagram("G3.2", "G3.2 Context map bounded context dan ACL")
    X = [10, 354, 698]
    BW = 260

    def bc(col, y, name, pkg, note=None, fill=TEAL_L, stroke=TEAL):
        v = "<b>%s</b><br><font face=\"Courier New\">%s</font>" % (name, pkg)
        if note:
            v += "<br><i>%s</i>" % note
        return d.box(X[col], y, BW, 116, v, fill=fill, stroke=stroke)

    # eksternal atas
    google = d.box(X[0], 0, BW, 80, "<b>Google OIDC</b>", fill=ORAN_L, stroke=ORAN)
    tripay = d.box(X[1], 0, BW, 80, "<b>Tripay sandbox</b>", fill=ORAN_L, stroke=ORAN)
    smtp = d.box(X[2], 0, BW, 80, "<b>Server SMTP</b>", fill=ORAN_L, stroke=ORAN)

    d.box(0, 104, 968, 788, "<b>Sistem inti EventBEMHIM:<br>api + worker, satu DB eventbem</b>",
          fill="#FCFCFC", stroke=TEAL, valign="bottom", align="left", dashed=True,
          extra="spacingLeft=12;spacingBottom=8")
    acl_g = d.box(X[0] + 30, 180, BW - 60, 56, "<b>ACL</b> OIDC", fill=WHITE, stroke=ORAN)
    acl_t = d.box(X[1] + 30, 180, BW - 60, 56, "<b>ACL</b> payment/tripay", fill=WHITE, stroke=ORAN)
    ad_s = d.box(X[2] + 30, 180, BW - 60, 56, "adapter mailer", fill=WHITE, stroke=GRAY)

    ident = bc(0, 290, "Identity and Access", "auth, org")
    pay = bc(1, 290, "Payment", "payment")
    notif = bc(2, 290, "Notification", "notify, mailer", note="konsumen event status")
    catalog = bc(0, 476, "Event Catalog", "events")
    reg = bc(1, 476, "Registration and Ticketing", "registration, ticket")
    ledger = bc(2, 476, "Funding Ledger", "ledger")
    audit = bc(0, 662, "Audit", "audit", note="dari semua konteks")
    att = bc(1, 662, "Attendance", "attendance")
    cert = bc(2, 662, "Certification", "certificate")
    acl_a = d.box(X[1] + 30, 818, BW - 60, 56, "<b>ACL</b> absensiclient", fill=WHITE, stroke=PURP)

    mitra = d.box(X[1] - 40, 944, BW + 80, 110,
                  "<b>Sistem mitra Absensi</b><br>OHS + PL, DB absensi sendiri", fill=PURP_L, stroke=PURP)

    # integrasi eksternal lewat ACL (L2)
    d.edge(google, acl_g, value="OIDC + PKCE", color=ORAN, start="block", exit=(0.5, 1), entry=(0.5, 0))
    d.edge(acl_g, ident, color=ORAN, exit=(0.5, 1), entry=(0.5, 0))
    d.edge(tripay, acl_t, value="REST + callback HMAC", color=ORAN, start="block",
           exit=(0.5, 1), entry=(0.5, 0))
    d.edge(acl_t, pay, color=ORAN, start="block", exit=(0.5, 1), entry=(0.5, 0))
    d.edge(ad_s, smtp, value="SMTP", color=GRAY, exit=(0.5, 0), entry=(0.5, 1))
    d.edge(notif, ad_s, color=GRAY, exit=(0.5, 0), entry=(0.5, 1))
    d.edge(att, acl_a, color=PURP, start="block", exit=(0.5, 1), entry=(0.5, 0))
    d.edge(acl_a, mitra, value="PUT /passes · webhook", color=PURP, start="block",
           exit=(0.5, 1), entry=(0.5, 0))

    # event domain antar konteks (koreografi lewat outbox -> RabbitMQ)
    ev = dict(color=TEAL, width=3)
    d.edge(pay, reg, value="pembayaran lunas", exit=(0.5, 1), entry=(0.5, 0), **ev)
    d.edge(reg, att, value="tiket terbit", exit=(0.5, 1), entry=(0.5, 0), **ev)
    d.edge(att, cert, value="hadir", exit=(1, 0.5), entry=(0, 0.5), **ev)
    gap_x = X[1] + BW + (X[2] - X[1] - BW) / 2.0
    d.edge(pay, ledger, value="", exit=(1, 0.8), entry=(0, 0.5),
           pts=[(gap_x, 290 + 0.8 * 116), (gap_x, 476 + 58)], **ev)
    d.text(gap_x - 41, 424, 82, 30, "jurnal", align="center", extra="fillColor=#FFFFFF")
    d.edge(catalog, reg, value="kuota", exit=(1, 0.5), entry=(0, 0.5), color=GRAY, dashed=True)

    d.text(0, 1076, 968, 120,
           "Panah tebal hijau tua: event domain lewat outbox → RabbitMQ (koreografi). "
           "Panah putus-putus: kueri sinkron di dalam proses. "
           "ACL: Anti-Corruption Layer. OHS + PL: Open Host Service dengan Published Language "
           "(Standard Webhooks).")
    return d


# =========================================================================
# G3.3 Sequence alur bayar -> tiket -> scan -> hadir -> sertifikat
# =========================================================================
def g33():
    d = Diagram("G3.3", "G3.3 Sequence alur utama lintas sistem")
    names = [("Peserta (SPA)", BLUE_L, BLUE), ("Tripay", ORAN_L, ORAN), ("api (inti)", TEAL_L, TEAL),
             ("RabbitMQ", GRAY_L, GRAY), ("worker (inti)", TEAL_L, TEAL),
             ("Absensi (mitra)", PURP_L, PURP), ("Panitia gerbang", PURP_L, PURP)]
    SP = 138
    X = [69 + SP * i for i in range(len(names))]
    for (n, f, s), x in zip(names, X):
        d.box(x - 64, 0, 128, 66, "<b>%s</b>" % n, fill=f, stroke=s, fs=FS)

    P, T, A, Q, Wk, Ab, G = range(7)
    rows = []  # (from, to, label, jenis)
    y = 122
    STEP = 58
    msgs = [
        (P, A, "1 daftar + consent", "sync"),
        (A, T, "2 buat transaksi", "sync"),
        (A, P, "3 instruksi bayar", "ret"),
        (P, T, "4 bayar (sandbox)", "sync"),
        (T, A, "5 callback PAID + HMAC", "async"),
        ("note", A, "verifikasi HMAC; satu transaksi DB: lunas + outbox", None),
        (Wk, Q, "6 relay outbox: ticket.requested", "async"),
        (Q, Wk, "7 konsumsi: terbitkan tiket", "async"),
        (Wk, Ab, "8 PUT /passes (API key)", "sync"),
        (A, P, "9 SSE: tiket + QR", "ret"),
        (G, Ab, "10 pindai QR: VALID", "sync"),
        (Ab, A, "11 webhook pindai (Standard Webhooks)", "async"),
        ("note", A, "cek webhook-id (idempoten); catat hadir + outbox", None),
        (Q, Wk, "12 event.closed: sertifikat PDF", "async"),
        (A, P, "13 unduh sertifikat + /verify", "ret"),
    ]
    for m in msgs:
        if m[0] == "note":
            x = X[m[1]] + 12
            d.box(x, y - 26, 380, 62, m[2], fill="#FFF8DC", stroke="#B08A00", align="left",
                  rounded=0, extra="spacingLeft=8")
            y += 76
            continue
        a, b, label, kind = m
        x1, x2 = X[a], X[b]
        lw = tw(label)
        mid = (x1 + x2) / 2.0
        lx = max(0, min(968 - lw, mid - lw / 2.0))
        d.text(lx, y - 32, lw, 28, label, align="center", valign="bottom",
               extra="fillColor=#FFFFFF")
        if kind == "sync":
            d.edge(sp=(x1, y), tp=(x2, y), straight=True, end="block", color="#1A1A1A")
        elif kind == "async":
            d.edge(sp=(x1, y), tp=(x2, y), straight=True, end="open", color="#1A1A1A")
        else:
            d.edge(sp=(x1, y), tp=(x2, y), straight=True, end="open", color="#1A1A1A", dashed=True)
        y += STEP
    y_end = y - 10
    # garis hidup digambar sebelum pesan agar berada di belakang
    lifelines = []
    for x in X:
        lifelines.append(dict(kind="e", id=d.nid(), value="",
                              style="edgeStyle=none;html=1;endArrow=none;dashed=1;dashPattern=6 6;"
                                    "strokeColor=#808080;strokeWidth=2;fontSize=%d;" % FS,
                              s=None, t=None, pts=[], sp=(x, 66), tp=(x, y_end), fs=FS))
    head = d.cells[:len(names)]
    d.cells = head + lifelines + d.cells[len(names):]
    d.text(0, y_end + 12, 968, 64,
           "Panah penuh: panggilan sinkron. Panah terbuka: pesan asinkron (callback, AMQP, webhook). "
           "Garis putus: balasan atau dorongan ke peserta.")
    return d


# =========================================================================
# G3.4 Deployment compose
# =========================================================================
def g34():
    d = Diagram("G3.4", "G3.4 Topologi deployment docker compose")
    X = [10, 266, 522, 778]
    BW = 180
    NETC = {"edge": BLUE, "core": TEAL, "partner": PURP, "absensi_db": GREEN, "egress": ORAN}

    def chips(*nets):
        return " · ".join('<font color="%s"><b>%s</b></font>' % (NETC[n], n) for n in nets)

    vis = d.box(X[0], 0, BW, 84, "Pengunjung (peramban)", fill=BLUE_L, stroke=BLUE)
    cf = d.box(X[1], 0, BW, 84, "Cloudflare (proxied)", fill=ORAN_L, stroke=ORAN)
    ngx = d.box(X[2], 0, BW, 84, "nginx existing (TLS)", fill=GRAY_L, stroke=GRAY)
    port = d.box(X[3], 0, BW, 84, "<b>127.0.0.1:3017</b><br>→ gateway:8080", fill=WHITE, stroke=RED)
    d.edge(vis, cf, exit=(1, 0.5), entry=(0, 0.5))
    d.edge(cf, ngx, exit=(1, 0.5), entry=(0, 0.5))
    d.edge(ngx, port, exit=(1, 0.5), entry=(0, 0.5))

    d.box(0, 124, 968, 640, "<b>docker compose: eventbemhim</b>", fill="#FCFCFC", stroke=GRAY,
          valign="top", align="left", dashed=True, extra="spacingLeft=12")
    gw = d.box(X[1], 176, X[2] + BW - X[1], 84,
               "<b>gateway</b> nginx-unprivileged<br>satu-satunya port publish · " + chips("edge"),
               fill=GRAY_L, stroke=GRAY)
    d.edge(port, gw, exit=(0.5, 1), entry=(1, 0.3), color=RED,
           pts=[(X[3] + BW / 2.0, 176 + 0.3 * 84)])

    web = d.box(X[0], 360, BW, 150, "<b>web</b><br>SPA React<br>" + chips("edge"), fill=BLUE_L, stroke=BLUE)
    api = d.box(X[1], 360, BW, 150, "<b>api</b> (Go)<br>" + chips("edge", "core", "partner", "egress"),
                fill=TEAL_L, stroke=TEAL)
    wk = d.box(X[2], 360, BW, 150, "<b>worker</b> (Go)<br>" + chips("core", "partner", "egress"),
               fill=TEAL_L, stroke=TEAL)
    ab = d.box(X[3], 360, BW, 150, "<b>absensi</b> (mitra)<br>" + chips("edge", "partner", "absensi_db"),
               fill=PURP_L, stroke=PURP)
    one = d.box(X[0], 590, BW, 150, "<b>one-shot</b><br>db-init, migrate, rabbitmq-init<br>" + chips("core"),
                fill=WHITE, stroke=GRAY, dashed=True)
    pg = d.cyl(X[1], 590, BW, 150, "<b>postgres</b><br>DB eventbem<br>" + chips("core"), fill=TEAL_L, stroke=TEAL)
    mq = d.cyl(X[2], 590, BW, 150, "<b>rabbitmq</b><br>quorum + DLQ<br>" + chips("core"),
               fill=GRAY_L, stroke=GRAY)
    adb = d.cyl(X[3], 590, BW, 150, "<b>absensi-db</b><br>DB absensi<br>" + chips("absensi_db"),
                fill=PURP_L, stroke=PURP)
    net = d.box(X[1], 820, X[2] + BW - X[1], 80, "<b>Internet keluar</b>: Tripay · Google OIDC · SMTP",
                fill=ORAN_L, stroke=ORAN)

    # edge
    d.edge(gw, web, value="/", color=BLUE, exit=(0, 0.5), entry=(0.5, 0))
    d.edge(gw, api, value="/api/", color=BLUE, exit=((X[1] + BW / 2.0 - X[1]) / (X[2] + BW - X[1]), 1),
           entry=(0.5, 0))
    d.edge(gw, ab, value="/absensi/", color=BLUE, exit=(1, 0.75), entry=(0.5, 0),
           pts=[(X[3] + BW / 2.0, 176 + 0.75 * 84)])
    # core
    d.edge(api, pg, color=TEAL, exit=(0.5, 1), entry=(0.5, 0))
    d.edge(wk, mq, color=TEAL, exit=(0.5, 1), entry=(0.5, 0))
    d.edge(wk, pg, color=TEAL, exit=(0.2, 1), entry=(0.85, 0),
           pts=[(X[2] + 0.2 * BW, 550), (X[1] + 0.85 * BW, 550)])
    d.edge(one, pg, color=TEAL, exit=(1, 0.5), entry=(0, 0.5), dashed=True)
    # partner
    d.edge(wk, ab, value="PUT<br>/passes", color=PURP, exit=(1, 0.3), entry=(0, 0.3))
    d.edge(ab, api, value="webhook", color=PURP, exit=(0.2, 0), entry=(0.9, 0),
           pts=[(X[3] + 0.2 * BW, 318), (X[1] + 0.9 * BW, 318)])
    # absensi_db
    d.edge(ab, adb, color=GREEN, exit=(0.5, 1), entry=(0.5, 0))
    # egress
    d.edge(api, net, color=ORAN, exit=(0, 0.85), entry=(0, 0.5),
           pts=[(228, 360 + 0.85 * 150), (228, 860)])
    d.edge(wk, net, color=ORAN, exit=(1, 0.85), entry=(1, 0.5),
           pts=[(740, 360 + 0.85 * 150), (740, 860)])
    d.text(120, 776, 100, 30, '<font color="%s"><b>egress</b></font>' % ORAN, align="right")
    d.text(748, 776, 100, 30, '<font color="%s"><b>egress</b></font>' % ORAN)

    leg = [("edge", "gateway, web, api, absensi (subnet EDGE_SUBNET)"),
           ("core", "internal: api, worker, postgres, rabbitmq, one-shot"),
           ("partner", "internal: api, worker, absensi"),
           ("absensi_db", "internal: absensi, absensi-db"),
           ("egress", "api, worker (keluar ke Tripay, Google, SMTP)")]
    d.text(0, 930, 968, 32, "<b>Jaringan compose</b> (port postgres dan rabbitmq tidak dipublish)")
    for k, (n, txt) in enumerate(leg):
        yy = 968 + k * 38
        d.line(4, yy + 16, 56, yy + 16, color=NETC[n], width=4)
        d.text(66, yy, 902, 34, '<font color="%s"><b>%s</b></font>: %s' % (NETC[n], n, txt),
               valign="middle")
    return d


# =========================================================================
# G4.1 Roadmap 5 fase + Strangler Fig
# =========================================================================
def g41():
    d = Diagram("G4.1", "G4.1 Roadmap adopsi 5 fase dan Strangler Fig")
    XA, WA = 0, 240
    XB, WB = 262, 420
    XC, WC = 704, 264
    d.box(XA, 0, WA, 64, "<b>Fase (P3)</b>", fill=GRAY_L, stroke=GRAY)
    d.box(XB, 0, WB, 64, "<b>Kegiatan EventBEMHIM</b>", fill=GRAY_L, stroke=GRAY)
    d.box(XC, 0, WC, 64, "<b>Strangler Fig / Parallel Run (P4)</b>", fill=GRAY_L, stroke=GRAY)
    d.box(0, 80, 968, 64, "<b>TOGAF ADM Fase F (Migration Planning)</b>: urutan transisi, prioritas, rencana migrasi",
          fill=TEAL, stroke=TEAL, extra="fontColor=#FFFFFF")
    rows = [
        ("1 Assessment",
         "Petakan silo (Google Form, WhatsApp, spreadsheet); wawancara panitia; analisis pemangku kepentingan",
         "Kondisi awal: semua proses masih manual"),
        ("2 Design",
         "Arsitektur target empat domain; analisis gap; ADR (monolith-first modular, Tripay)",
         "Pilih modul pertama: pendaftaran + pembayaran"),
        ("3 Integrasi Data",
         "Skema DB eventbem; impor data peserta lama (CSV); tata kelola data dan UU PDP",
         "Strangler start: satu event pilot, Parallel Run dengan Google Form"),
        ("4 Integrasi Aplikasi",
         "REST API, webhook, RabbitMQ; sistem mitra absensi; sertifikat otomatis",
         "Partial migration: absensi QR + sertifikat; rekap WhatsApp berhenti bila hasil sama"),
        ("5 Optimization",
         "Pantau metrik, DLQ, dan alur macet; evaluasi; Tripay mode produksi",
         "Full migration: Google Form dan rekap manual dimatikan"),
    ]
    y = 168
    H = 118
    prev = None
    for ph, act, sf in rows:
        p = d.box(XA, y, WA, H, "<b>%s</b>" % ph, fill=TEAL_L, stroke=TEAL)
        d.box(XB, y, WB, H, act, fill=WHITE, stroke=GRAY, align="left", extra="spacingLeft=10")
        d.box(XC, y, WC, H, sf, fill=PURP_L, stroke=PURP, align="left", extra="spacingLeft=10")
        if prev:
            d.edge(prev, p, exit=(0.5, 1), entry=(0.5, 0), color=TEAL, width=3)
        prev = p
        y += H + 28
    d.text(0, y - 8, 968, 92,
           "Ganti vendor pembayaran memakai Branch by Abstraction (antarmuka payment.Provider). "
           "Selama Parallel Run, rekap pendaftar, lunas, dan hadir dibandingkan dengan data lama.")
    return d


# =========================================================================
# L.1 ERD ringkas
# =========================================================================
def l1():
    d = Diagram("L.1", "L.1 ERD ringkas DB eventbem dan DB absensi")
    X = [0, 349, 698]
    W = 240

    def eh(n):
        return 80 + 26 * n

    def ent(col, y, name, attrs, fill=TEAL_L, stroke=TEAL):
        v = "<b>%s</b><hr>%s" % (name, "<br>".join(attrs))
        return d.box(X[col], y, W, eh(len(attrs)), v, fill=fill, stroke=stroke, align="left",
                     valign="top", rounded=0, extra="spacingLeft=8;spacingTop=4")

    org = ent(0, 0, "organizations", ["id PK", "slug UQ", "name"])
    usr = ent(0, 200, "users", ["id PK", "email UQ", "role", "erased_at"])
    con = ent(0, 426, "consents", ["id PK", "user_id FK", "notice_version"])
    ent(0, 626, "audit_log", ["seq PK", "source_system", "prev_mac, mac"], fill=GRAY_L, stroke=GRAY)
    evt = ent(1, 0, "events", ["id PK", "org_id FK", "capacity, price_idr", "status"])
    reg = ent(1, 226, "registrations", ["id PK", "event_id FK", "user_id FK", "status, hold_until"])
    pay = ent(1, 452, "payments", ["id PK", "registration_id FK", "merchant_ref UQ", "status"])
    led = ent(1, 678, "ledger_entries", ["id PK", "event_id FK", "kind, direction", "amount"])
    ent(2, 0, "outbox", ["id PK", "event_type", "correlation_id", "published_at"], fill=GRAY_L, stroke=GRAY)
    tik = ent(2, 226, "tickets", ["id PK", "registration_id UQ", "short_code UQ", "version"])
    att = ent(2, 452, "attendances", ["ticket_id UQ", "external_scan_id UQ", "scanned_at"])
    cer = ent(2, 652, "certificates", ["registration_id UQ", "serial UQ", "verify_code UQ"])

    GY = 900
    d.box(0, GY, 968, 248, "<b>DB absensi (sistem mitra)</b>: tanpa FK ke DB inti; kunci bersama ticket_ref lewat API",
          fill="#FCFAFF", stroke=PURP, valign="top", align="left", dashed=True, rounded=0,
          extra="spacingLeft=10")
    dev = ent(0, GY + 48, "devices", ["id PK", "event_ref", "key_hash"], fill=PURP_L, stroke=PURP)
    scn = ent(1, GY + 48, "scans", ["id PK", "pass_id FK", "device_id FK", "result"], fill=PURP_L, stroke=PURP)
    pas = ent(2, GY + 48, "passes", ["ticket_ref PK", "code_hash UQ", "status, version"], fill=PURP_L, stroke=PURP)

    one_many = dict(start="ERmandOne", end="ERmany")
    d.edge(org, evt, exit=(1, 0.4), entry=(0, 0.4), **one_many)
    d.edge(usr, reg, exit=(1, 0.5), entry=(0, 0.4), **one_many)
    d.edge(usr, con, exit=(0.5, 1), entry=(0.5, 0), **one_many)
    d.edge(evt, reg, exit=(0.5, 1), entry=(0.5, 0), **one_many)
    d.edge(reg, pay, exit=(0.5, 1), entry=(0.5, 0), **one_many)
    d.edge(evt, led, exit=(0, 0.85), entry=(0, 0.5),
           pts=[(322, 0.85 * eh(4)), (322, 678 + eh(4) / 2.0)], **one_many)
    d.edge(reg, tik, exit=(1, 0.5), entry=(0, 0.5), start="ERmandOne", end="ERone")
    d.edge(tik, att, exit=(0.5, 1), entry=(0.5, 0), start="ERmandOne", end="ERzeroToOne")
    d.edge(reg, cer, exit=(1, 0.85), entry=(0, 0.5), start="ERmandOne", end="ERzeroToOne",
           pts=[(664, 226 + 0.85 * eh(4)), (664, 652 + eh(3) / 2.0)])
    d.edge(tik, pas, exit=(1, 0.5), entry=(1, 0.5), color=PURP, dashed=True, end="open",
           pts=[(954, 226 + eh(4) / 2.0), (954, GY + 48 + eh(3) / 2.0)])
    d.edge(pas, scn, exit=(0, 0.5), entry=(1, 0.5), **one_many)
    d.edge(dev, scn, exit=(1, 0.5), entry=(0, 0.5), **one_many)
    return d


ALL = [g21, g31, g32, g33, g34, g41, l1]


def main():
    check_only = "--check" in sys.argv
    bad = 0
    for fn in ALL:
        d = fn()
        info = d.font_check()
        path = os.path.join(OUT, "%s.drawio" % d.code)
        if not check_only:
            with open(path, "w", encoding="utf-8") as f:
                f.write(d.xml())
        status = "OK" if info["ok"] else "GAGAL"
        if not info["ok"]:
            bad += 1
        print("%-5s %-5s lebar=%dpx tinggi=%dpx huruf_min=%dpx -> %.2f pt di lebar 397 pt"
              % (d.code, status, info["width"], info["height"], info["min_fs"], info["min_pt"]))
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
