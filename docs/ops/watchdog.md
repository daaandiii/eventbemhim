# Watchdog Eventbemhim (dipanggil CronCreate `7,27,47 * * * *`)

Tujuan: memastikan loop semalaman tidak macet. Jangan menjalankan `/goal` dari sini (slash command tidak dijalankan dari jadwal).

1. `date` dan `touch .agent/heartbeat`. Baca `docs/PROGRESS.md` bagian **Sedang berjalan** (run ID, waktu mulai, langkah berikut) dan **Gate**.
2. Bila ada workflow yang tercatat berjalan dan belum ada notifikasi selesainya: periksa `journal.jsonl` run tersebut.
   - Ada aktivitas < 40 menit: jangan lakukan apa pun pada run itu.
   - Tidak bergerak > 40 menit: `TaskStop`, lalu luncurkan ulang dengan `resumeFromRunId` (catat di PROGRESS.md).
3. Bila tidak ada workflow aktif padahal milestone belum selesai: luncurkan milestone/track berikutnya sesuai §10 (≤8 agen aktif total).
4. Cek gate waktu (§10.3). Gate yang terlewat: hentikan run yang melewatinya, tandai sisa item DEFERRED, lanjut ke prioritas berikutnya. Gate tidak pernah digeser.
5. `scripts/agent/disk-guard.sh check` dan `scripts/agent/mem-guard.sh`. LOW → `disk-guard.sh clean` (hanya artefak proyek) + kurangi paralel. STOP/CRITICAL → tunda build berat, kerjakan dokumen.
6. `perl -e 'alarm 20; exec @ARGV' docker info >/dev/null`. Gagal 2× berturut-turut → catat BLOCKED-DOCKER, lanjut pekerjaan non-Docker. JANGAN restart Docker Desktop (user: sistem tidak boleh disentuh; stack uji-zetset ikut terdampak).
7. Bila indikator goal sudah tidak ada: catat `GOAL-CLEARED` di PROGRESS.md dan MORNING_REPORT, lanjutkan kerja lewat tick watchdog.
8. Perbarui `docs/MORNING_REPORT.md` bila ada perubahan status penting.
9. Bila `make dod` menunjukkan semua DoD-MUST PASS/BLOCKED-EXTERNAL sah dan semua SHOULD DONE/DEFERRED: tulis MORNING_REPORT final, buat `docs/DONE`, kirim PushNotification, hapus deny `AskUserQuestion`/`EnterPlanMode` dari `.claude/settings.local.json`, lalu `CronDelete` semua job.
