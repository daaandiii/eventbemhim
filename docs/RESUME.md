# RESUME — cara melanjutkan / membereskan di pagi hari

## Melihat status cepat (read-only)

```bash
cd ~/dev/eventbemhim && scripts/agent/status.sh
```

## Bila sesi Claude Code masih terbuka

Cukup lihat `docs/MORNING_REPORT.md`. Bila loop masih berjalan dan ingin dihentikan: ketik `/goal clear`, lalu minta orkestrator berhenti.

## Bila sesi tertutup / Mac sempat restart

```bash
cd ~/dev/eventbemhim
cat .agent/session-id                    # ID sesi interaktif
claude --resume "$(cat .agent/session-id)"   # atau: claude --continue
```

Lalu ketik: `lanjutkan sesuai docs/PROGRESS.md`.

## Membereskan otomasi semalam

```bash
# 1) Matikan dead-man switch
launchctl bootout gui/$(id -u)/com.eventbemhim.resume 2>/dev/null; rm -f ~/Library/LaunchAgents/com.eventbemhim.resume.plist
# 2) Hentikan run headless bila ada
[ -f .agent/headless.pid ] && kill "$(cat .agent/headless.pid)"
# 3) Izinkan lagi pertanyaan/plan mode: hapus "AskUserQuestion" dan "EnterPlanMode" dari .claude/settings.local.json
# 4) Email ke semua peserta (setelah review): kosongkan MAIL_SMTP_RECIPIENT_ALLOWLIST dan MAIL_SMTP_MAX_SENDS di .env
```

Langkah manual lain (domain, Cloudflare, nginx, Google Console, identitas laporan, rotasi kredensial): `docs/ops/manual-steps.md` dan docs/PLAN.md §14.
