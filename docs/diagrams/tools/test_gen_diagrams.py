#!/usr/bin/env python3
"""Uji unit pembangkit diagram (pustaka standar saja).

Jalankan dari root repo:
    python3 -m unittest discover -s docs/diagrams/tools -p 'test_*.py' -v
"""
import os
import sys
import unittest
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import gen_diagrams as g  # noqa: E402

EXPECTED = ["G2.1", "G3.1", "G3.2", "G3.3", "G3.4", "G4.1", "L.1"]


class TestDiagrams(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.diagrams = [fn() for fn in g.ALL]

    def test_daftar_kode_lengkap(self):
        self.assertEqual([d.code for d in self.diagrams], EXPECTED)

    def test_aturan_huruf_minimal_8pt(self):
        for d in self.diagrams:
            info = d.font_check()
            self.assertTrue(info["ok"], "%s: %.2f pt" % (d.code, info["min_pt"]))
            self.assertGreaterEqual(info["min_pt"], g.MIN_PT)

    def test_xml_tidak_terkompresi_dan_utuh(self):
        for d in self.diagrams:
            root = ET.fromstring(d.xml().encode("utf-8"))
            self.assertEqual(root.tag, "mxfile")
            self.assertEqual(root.get("compressed"), "false")
            diagram = root.find("diagram")
            self.assertIsNotNone(diagram.find("mxGraphModel"), d.code)

    def test_id_unik_dan_rujukan_garis_valid(self):
        for d in self.diagrams:
            root = ET.fromstring(d.xml().encode("utf-8"))
            cells = root.iter("mxCell")
            ids = []
            refs = []
            for c in cells:
                ids.append(c.get("id"))
                for attr in ("source", "target", "parent"):
                    if c.get(attr):
                        refs.append(c.get(attr))
            self.assertEqual(len(ids), len(set(ids)), "%s: id ganda" % d.code)
            missing = set(refs) - set(ids)
            self.assertFalse(missing, "%s: rujukan tanpa sel %s" % (d.code, missing))

    def test_semua_teks_punya_ukuran_huruf_eksplisit(self):
        for d in self.diagrams:
            for c in d.cells:
                if c["value"]:
                    self.assertIn("fontSize=", c["style"], "%s %s" % (d.code, c["id"]))

    def test_tanpa_tanda_pisah_panjang(self):
        for d in self.diagrams:
            self.assertNotIn("—", d.xml(), d.code)

    def test_font_check_menolak_huruf_kecil(self):
        d = g.Diagram("T.0", "uji")
        d.box(0, 0, 968, 40, "teks kecil", fs=12)
        self.assertFalse(d.font_check()["ok"])


if __name__ == "__main__":
    unittest.main()
