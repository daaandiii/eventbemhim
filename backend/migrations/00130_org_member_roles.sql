-- 00130_org_member_roles: peran panitia per organisasi (BL-60, RBAC panel).
--
-- Peran: ketua | bendahara | sekretaris | gerbang | anggota. Matriks rute per peran ada di
-- docs/decisions/bl-60-rbac.md dan ekstensi x-org-roles di api/openapi.yaml; penegakan di
-- httpx.Registrar.HandleOrg (403 FORBIDDEN_ROLE).
--
-- Anggota baru setelah migrasi default 'anggota' (least privilege). SEMUA anggota yang sudah ada
-- dijadikan 'ketua': sebelum BL-60 setiap anggota punya hak penuh, jadi menurunkan mereka akan
-- memutus akses produksi/demo (kas, gerbang, tutup event) saat migrasi berjalan. Ketua kemudian
-- menurunkan peran anggota lain lewat halaman Anggota.
--
-- Aman untuk DB produksi berisi data: ADD COLUMN dengan default konstan hanya mengubah katalog,
-- UPDATE menyentuh tabel kecil (anggota panitia), dan lock_timeout mencegah antre lama.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE org_members
    ADD COLUMN role text NOT NULL DEFAULT 'anggota'
        CONSTRAINT org_members_role_check
        CHECK (role IN ('ketua', 'bendahara', 'sekretaris', 'gerbang', 'anggota'));

UPDATE org_members SET role = 'ketua';

CREATE INDEX org_members_ketua_idx ON org_members (org_id) WHERE role = 'ketua';

-- +goose Down
SET LOCAL lock_timeout = '5s';

DROP INDEX IF EXISTS org_members_ketua_idx;

ALTER TABLE org_members
    DROP COLUMN IF EXISTS role;
