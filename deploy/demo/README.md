# Stack demo kelas terpisah dari produksi (BL-38)

Demo kuliah (Tripay sandbox, akun demo, seed, reset data) dan event nyata (uang sungguhan, data
peserta) tidak boleh berbagi stack. Stack demo berjalan di server yang sama, tetapi sebagai project
compose lain dengan checkout, `.env`, port, jaringan, volume, image, dan subdomain sendiri. Semua
operasi lewat `deploy/demo/stack.sh`, yang menolak berjalan bila konfigurasinya bisa menyentuh
produksi.

| Aspek | Produksi | Demo |
|---|---|---|
| Folder checkout | `/home/dandi/eventbemhim` | `/home/dandi/eventbemhim-demo` (checkout lain) |
| Project compose | `eventbemhim` | `eventbemhim-demo` (`COMPOSE_PROJECT_NAME` di `.env`) |
| Port gateway | `127.0.0.1:3017` | `127.0.0.1:3018` (`GATEWAY_PORT`) |
| Jaringan edge / upstream | `172.30.17.0/24`, `172.30.18.0/24` | `172.30.27.0/24`, `172.30.28.0/24` (`EDGE_SUBNET`, `UPSTREAM_NET`) |
| Volume data | `eventbemhim_pgdata`, ... | `eventbemhim-demo_pgdata`, ... |
| Image | `eventbemhim/<service>:local` | `eventbemhim-demo/<service>:local` (otomatis dari nama project) |
| Domain | `bemhim.dandi.biz.id` | subdomain demo, mis. `demo-bemhim.dandi.biz.id` |
| Tripay | produksi setelah go-live | sandbox, dipaksa `deploy/demo/compose.demo.yml` |
| Seed dan reset | ditolak pagar instans demo | `deploy/demo/stack.sh seed` / `reset` |
| Backup dan `scripts/ops/deploy.sh` | ya | tidak (skrip ops menolak project selain `eventbemhim`; data demo sintetis) |

## Pemasangan (sekali)

1. Checkout terpisah, di luar folder produksi:

   ```bash
   git clone /home/dandi/eventbemhim /home/dandi/eventbemhim-demo
   cd /home/dandi/eventbemhim-demo
   ```

   Pembaruan berikutnya cukup `git pull` di folder demo. Folder produksi tidak disentuh.

2. `.env` demo dari templat, lalu isi yang kosong:

   ```bash
   cp deploy/demo/demo.env.example .env && chmod 600 .env
   ```

   - Semua rahasia diisi BARU (`openssl rand -hex 32` per kunci, lihat tabel rahasia di
     `README.md` utama). Jangan menyalin dari `.env` produksi: kebocoran stack demo tidak boleh
     membuka produksi.
   - `PUBLIC_BASE_URL` = subdomain demo. `DEMO_PASSWORD` berbeda dari produksi.
   - Tripay: kunci merchant SANDBOX. URL sandbox dipaksa overlay walau `.env` salah isi.
   - Email: biarkan `MAIL_DELIVERY=log`, kecuali memakai akun SMTP terpisah dari produksi
     (kuota penyedia SMTP ikut terpakai).
   - `COMPOSE_PROJECT_NAME`, `COMPOSE_FILE`, `GATEWAY_PORT`, `EDGE_SUBNET`, `UPSTREAM_NET`, dan
     `GW_TRUSTED_PROXY` jangan dihapus. Ubah subnet hanya bila bentrok dengan jaringan Docker lain.

3. Penanda host demo, HANYA di folder demo (pagar seed jalur A):

   ```bash
   hostname > .demo-host
   ```

4. DNS dan proxy depan (langkah user):
   - Cloudflare: record subdomain demo (proxied, SSL Flexible sama dengan produksi).
   - nginx-proxy: salin vhost produksi yang sudah berjalan, ganti `server_name` ke subdomain demo
     dan port upstream `3017` menjadi `3018`. Tanpa redirect http ke https (Cloudflare Flexible).
     Bila proxy depan menjangkau gateway lewat jaringan Docker (bukan port host), sambungkan ke
     `eventbemhim-demo_edge` setelah `stack.sh up` dan arahkan ke kontainer
     `eventbemhim-demo-gateway-1:8080`. `GW_TRUSTED_PROXY` di templat sudah mencakup kedua cara.
   - Batas `limit_conn` per IP di vhost demo: naikkan atau hapus seperti rekomendasi L4-06
     (wajib sebelum uji beban, lihat `scripts/loadtest/README.md`).
   - Google login (opsional): tambahkan redirect URI
     `https://<subdomain demo>/api/v1/auth/google/callback` pada OAuth client.

5. Periksa, naikkan, isi data:

   ```bash
   deploy/demo/stack.sh cek     # semua baris OK; tidak mengubah apa pun
   deploy/demo/stack.sh up      # build image eventbemhim-demo/*, lalu up -d
   deploy/demo/stack.sh seed    # seed + gerbang Event A + self-check
   deploy/verify-ingress.sh     # project dan port dibaca dari .env demo
   ```

## Pemakaian per sesi kelas

```bash
cd /home/dandi/eventbemhim-demo
deploy/demo/stack.sh start                              # atau `up` setelah git pull
CONFIRM=eventbemhim-demo deploy/demo/stack.sh reset     # data demo bersih (opsional)
make demo-accounts                                      # email akun demo; sandi = DEMO_PASSWORD
deploy/demo/stack.sh tripaysim -merchant-ref EBH-... -reference T... -fetch -scenario paid
deploy/demo/stack.sh stop                               # sesudah kelas (tetap mati setelah reboot)
```

`reset` menghentikan dan menghapus kontainer demo, menghapus TIGA volume data berlabel project
`eventbemhim-demo` (dicek labelnya satu per satu), menaikkan ulang stack (db-init, migrate,
rabbit-init otomatis), lalu seed dan self-check ketat. Jaringan tidak dihapus, jadi proxy depan
yang di-attach tidak terputus. Tidak ada cadangan: data demo sintetis.

## Seed hanya di stack demo

- Jalur seed di server: `deploy/demo/stack.sh seed` (atau `reset`). Sebelum seed, pagar memeriksa:
  `DEMO_MODE=true` dan `.demo-host` berisi nama host (pagar jalur A, `scripts/demo/lib.sh`),
  `COMPOSE_PROJECT_NAME=eventbemhim-demo` di `.env` dan tidak ditimpa shell, compose benar-benar
  merender project `eventbemhim-demo`, image tidak bernama image produksi, dan folder ini bukan
  folder kerja project produksi (label kontainer `eventbemhim`). Kontainer seed lalu memeriksa ulang
  `DEMO_MODE` dan penanda host sebelum menyentuh DB.
- Checkout produksi tidak punya `.demo-host` dan `PUBLIC_BASE_URL`-nya bukan localhost, jadi seed,
  `demo-reset`, dan uji beban di sana selalu ditolak.
- `make seed`, `make demo-seed`, dan `make demo-reset` ditolak di checkout demo selama
  `check_project` jalur A (`scripts/demo/lib.sh`) hanya mengenal project `eventbemhim`. Pakai `stack.sh`.
- Jangan menjalankan `make dod`/`make e2e` di checkout demo tanpa `BASE_URL=http://127.0.0.1:3018`:
  bawaan skrip itu port produksi 3017.

## Kenapa pagar ini perlu

Checkout demo yang lupa `COMPOSE_PROJECT_NAME` dianggap compose sebagai project produksi
`eventbemhim`: `up` membuat ulang kontainer produksi dengan `.env` demo dan memasang volume data
produksi, dan seed atau reset di sana mengenai DB produksi. Pagar `stack.sh` menolak sebelum satu
perintah compose pun dijalankan. Cek isolasi juga menolak port 3017, subnet produksi atau subnet
yang sudah dipakai jaringan Docker lain, `GW_TRUSTED_PROXY` di luar subnet edge demo, host publik
produksi, dan `COMPOSE_FILE` tanpa overlay demo.

## Sumber daya dan pembongkaran

- Batas memori sama dengan produksi (sekitar 2,3 GiB total `mem_limit`; pemakaian nyata jauh di
  bawahnya). Hentikan dengan `stack.sh stop` di luar jam kelas; `restart: unless-stopped` membuat
  stack yang dihentikan tetap mati setelah server reboot.
- Bongkar total: `CONFIRM=eventbemhim-demo deploy/demo/stack.sh hapus` (kontainer, jaringan,
  volume demo), lepaskan proxy depan dari `eventbemhim-demo_edge` lebih dulu bila di-attach,
  lalu hapus vhost dan record DNS demo. Image `eventbemhim-demo/*` bisa dihapus dengan
  `docker image rm`.
