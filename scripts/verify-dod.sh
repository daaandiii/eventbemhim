#!/usr/bin/env bash
# verify-dod.sh: cek Definition of Done (PLAN §13), mencetak tabel PASS/FAIL/BLOCKED-EXTERNAL/SKIP.
# Tidak pernah mencetak isi .env, nilai rahasia, atau temuan PII (hanya jumlah/berkas).
# Variabel opsional:
#   BASE_URL (default http://127.0.0.1:3017), COMPOSE (default "docker compose")
#   DOD_SKIP="D3a,D4"  lewati cek tertentu (status SKIP)
#   DOD_FAST=1         jangan jalankan suite berat (e2e, make test, tes keamanan); pakai artifacts/ terakhir
#   DOD_RUN_CI=1       jalankan `make ci` lokal bila status CI GitHub tidak hijau/tidak terjangkau
# Kode keluar: 0 = semua PASS (D3b boleh BLOCKED-EXTERNAL), 1 = ada FAIL, 3 = tanpa FAIL tetapi ada SKIP.
set -uo pipefail

BASE_URL="${BASE_URL:-http://127.0.0.1:3017}"
COMPOSE="${COMPOSE:-docker compose}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 2

ART="$ROOT/artifacts"
mkdir -p "$ART"
DOD_SKIP="${DOD_SKIP:-}"
DOD_FAST="${DOD_FAST:-0}"

LONG_RUNNING=(gateway web api worker absensi postgres absensi-db rabbitmq)
ONE_SHOT=(db-init rabbitmq-init migrate)

declare -a ROW_ID ROW_STATUS ROW_NOTE
record() { ROW_ID+=("$1"); ROW_STATUS+=("$2"); ROW_NOTE+=("$3"); }

# ---------------------------------------------------------------- D1
check_d1() {
  local ps_out problems="" svc line state health code
  if ! ps_out="$($COMPOSE ps -a --format '{{.Service}}|{{.State}}|{{.Health}}|{{.ExitCode}}' 2>/dev/null)"; then
    record D1 FAIL "docker compose ps gagal"
    return
  fi
  for svc in "${LONG_RUNNING[@]}"; do
    line="$(grep -E "^${svc}\|" <<<"$ps_out" | head -n1)"
    if [[ -z "$line" ]]; then problems+=" ${svc}:tidak-ada"; continue; fi
    IFS='|' read -r _ state health _ <<<"$line"
    if [[ "$state" != "running" || "$health" != "healthy" ]]; then
      problems+=" ${svc}:${state}/${health:-tanpa-health}"
    fi
  done
  for svc in "${ONE_SHOT[@]}"; do
    line="$(grep -E "^${svc}\|" <<<"$ps_out" | head -n1)"
    if [[ -z "$line" ]]; then problems+=" ${svc}:tidak-ada"; continue; fi
    IFS='|' read -r _ state _ code <<<"$line"
    if [[ "$state" != "exited" || "$code" != "0" ]]; then
      problems+=" ${svc}:${state}(${code})"
    fi
  done

  # Port 3017 hanya boleh listen di loopback.
  local listeners bad
  if command -v lsof >/dev/null 2>&1; then
    listeners="$(lsof -nP -iTCP:3017 -sTCP:LISTEN 2>/dev/null | awk 'NR>1{print $9}' | sort -u)"
    if [[ -z "$listeners" ]]; then
      problems+=" port3017:tidak-listen"
    else
      bad="$(grep -vE '^(127\.0\.0\.1|\[::1\]):3017$' <<<"$listeners" | tr '\n' ' ')"
      [[ -n "$bad" ]] && problems+=" port3017:terbuka-di:${bad% }"
    fi
  else
    problems+=" lsof:tidak-ada"
  fi
  local published
  published="$($COMPOSE port gateway 8080 2>/dev/null | tr '\n' ' ')"
  if [[ -n "$published" && ! "$published" =~ ^127\.0\.0\.1:3017[[:space:]]*$ ]]; then
    problems+=" compose-port:${published% }"
  fi

  if [[ -z "$problems" ]]; then
    record D1 PASS "8 service healthy, 3 one-shot Exited(0), 3017 hanya 127.0.0.1"
  else
    record D1 FAIL "${problems# }"
  fi
}

# ---------------------------------------------------------------- D2
http_code() {
  curl -s -o /dev/null -w '%{http_code}' --max-time 5 "${BASE_URL}$1" 2>/dev/null || true
}

check_d2() {
  local problems="" path want got
  local -a checks=(
    "/api/healthz 200"
    "/ 200"
    "/absensi/ 200"
    "/gw-healthz 200"
    "/metrics 404"
    "/api/v1/webhooks/absensi 404"
    "/absensi/api/v1/passes 404"
    "/absensi/api/v1/devices 404"
    "/absensi/api/v1/webhook-deliveries 404"
    "/absensi/api/v1/status 404"
  )
  local item
  for item in "${checks[@]}"; do
    path="${item% *}"; want="${item##* }"
    got="$(http_code "$path")"
    [[ "$got" == "$want" ]] || problems+=" ${path}=${got:-000}(harap ${want})"
  done
  if [[ -z "$problems" ]]; then
    record D2 PASS "endpoint publik 200, internal & /metrics 404"
  else
    record D2 FAIL "${problems# }"
  fi
}

# ---------------------------------------------------------------- util D3..D7
skipped() { [[ ",${DOD_SKIP}," == *",$1,"* ]] && { record "$1" SKIP "dilewati (DOD_SKIP)"; return 0; }; return 1; }

# psql_core SQL: jalankan kueri baca di DB eventbem lewat superuser kontainer (keluaran -tA).
psql_core() { $COMPOSE exec -T postgres psql -X -q -tA -U postgres -d eventbem -c "$1" 2>/dev/null; }

# fresh FILE MENIT: berkas ada dan diubah dalam N menit terakhir.
fresh() { [[ -f "$1" ]] && [[ -n "$(find "$1" -mmin "-$2" 2>/dev/null)" ]]; }

# go_json_counts FILE -> "pass fail" (hanya event per-tes).
go_json_counts() {
  jq -rs '[.[] | select(.Test != null and (.Test | contains("/") | not))] as $t |
    "\([$t[] | select(.Action == "pass")] | length) \([$t[] | select(.Action == "fail")] | length)"' "$1" 2>/dev/null || echo "0 0"
}

# ---------------------------------------------------------------- D3a
check_d3a() {
  skipped D3a && return
  local log="$ART/e2e-vertical-slice.log" rc=0 summary problems=""
  if [[ "$DOD_FAST" != "1" ]]; then
    bash "$ROOT/scripts/e2e/vertical-slice.sh" >"$log" 2>&1 || rc=$?
  elif [[ -f "$log" ]]; then
    grep -q "FAIL  " "$log" && rc=1
  else
    rc=99
  fi
  summary="$(grep -E '^Ringkasan:' "$log" 2>/dev/null | tail -1)"
  jq -n --arg s "${summary:-}" --argjson rc "$rc" --arg at "$(date -u +%FT%TZ)" \
    '{suite:"vertical-slice", exit:$rc, summary:$s, at:$at}' >"$ART/e2e-vertical-slice.json"
  if [[ "$rc" == 99 ]]; then problems+=" e2e:belum-pernah-dijalankan"
  elif [[ "$rc" != 0 ]]; then problems+=" e2e:${summary:-gagal(exit $rc)}"; fi

  # Alur pemicu templat email di luar irisan vertikal (verify, reset, account_exists, payment_expired,
  # certificate_reissued, erased): scripts/e2e/email-flows.sh. Log sengaja bukan e2e-*.log agar
  # angka e2e di docs/laporan/metrics.json (metrics.mjs) tidak berubah diam-diam.
  local mlog="$ART/email-flows.log" mrc=0 msummary=""
  if [[ "$DOD_FAST" != "1" ]]; then
    bash "$ROOT/scripts/e2e/email-flows.sh" >"$mlog" 2>&1 || mrc=$?
    msummary="$(grep -E '^Ringkasan:' "$mlog" 2>/dev/null | tail -1)"
    [[ "$mrc" != 0 ]] && problems+=" email-flows:${msummary:-gagal(exit $mrc)}"
  fi

  # email_log: semua templat harus pernah tercatat (tanpa alamat), kecuali yang butuh pihak luar:
  # mailtest (SMTP nyata, D3b) dan google_linked (login Google live; PLAN §13: butuh tindakan manusia -> §14).
  local tpl want_tpl missing_tpl="" t note_ext=""
  tpl="$(psql_core "SELECT string_agg(DISTINCT template, ' ') FROM email_log")"
  want_tpl="$(grep -oE 'Tpl[A-Za-z]+ += "[a-z_]+"' "$ROOT/backend/internal/mailer/templates.go" 2>/dev/null | sed -E 's/.*"([a-z_]+)"/\1/')"
  for t in $want_tpl; do
    case "$t" in
      mailtest) continue ;;
      google_linked) [[ " $tpl " == *" $t "* ]] || note_ext="; google_linked: butuh login Google live (§14)"; continue ;;
    esac
    [[ " $tpl " == *" $t "* ]] || missing_tpl+="${missing_tpl:+,}$t"
  done
  [[ -n "$missing_tpl" ]] && problems+=" email_log-belum:${missing_tpl}"
  tpl="$(wc -w <<<"$tpl" | tr -d ' ')"
  note_ext="${msummary:+; email-flows ${msummary#Ringkasan: }}${note_ext}"

  # Mailpit hanya ada di compose tes.
  local mp note_mp="mailpit:compose-tes-tidak-aktif"
  if $COMPOSE -f docker-compose.yml -f docker-compose.test.yml ps --format '{{.Service}}|{{.State}}' 2>/dev/null | grep -q '^mailpit|running'; then
    mp="$($COMPOSE -f docker-compose.yml -f docker-compose.test.yml exec -T mailpit wget -qO- http://127.0.0.1:8025/api/v1/messages?limit=1 2>/dev/null | jq -r '.total // empty' 2>/dev/null)"
    if [[ "${mp:-0}" -ge 1 ]] 2>/dev/null; then note_mp="mailpit:${mp}-pesan"; else problems+=" mailpit:0-pesan"; fi
  fi
  if [[ -z "$problems" ]]; then
    record D3a PASS "${summary:-e2e lulus}; email_log ${tpl} templat${note_ext}; ${note_mp}"
  else
    record D3a FAIL "${problems# }${note_ext}; ${note_mp}"
  fi
}

# ---------------------------------------------------------------- D3b
check_d3b() {
  skipped D3b && return
  local real mail code loc evidence="" missing=""
  real="$(psql_core "SELECT count(*) FROM payments WHERE provider = 'tripay' AND NOT simulated AND provider_ref IS NOT NULL")"
  if [[ "${real:-0}" -ge 1 ]] 2>/dev/null; then evidence+=" tripay-sandbox:${real}"; else missing+=" tripay-sandbox:0"; fi
  mail="$(psql_core "SELECT count(*) FROM email_log WHERE template = 'mailtest' AND status = 'sent'")"
  if [[ "${mail:-0}" -ge 1 ]] 2>/dev/null; then
    [[ "$mail" -le 2 ]] && evidence+=" mailtest:${mail}" || evidence+=" mailtest:${mail}(>2)"
  else
    missing+=" mailtest:0"
  fi
  loc="$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' --max-time 8 "${BASE_URL}/api/v1/auth/google/login" 2>/dev/null || true)"
  code="${loc%% *}"
  if [[ "$code" =~ ^30[127]$ && "$loc" == *accounts.google.com* ]]; then evidence+=" google-discovery:OK"; else missing+=" google-discovery:${code:-000}"; fi
  if [[ -z "$missing" ]]; then
    record D3b PASS "${evidence# }"
  else
    record D3b BLOCKED-EXTERNAL "kurang:${missing}; bukti:${evidence:- -}"
  fi
}

# ---------------------------------------------------------------- D4
check_d4() {
  skipped D4 && return
  local problems="" notes="" rc=0 f p fl tp=0 tf=0
  if [[ "$DOD_FAST" != "1" ]]; then
    make -s -C "$ROOT" test >"$ART/make-test.log" 2>&1 || rc=$?
  fi
  for f in "$ART/go-test-backend.json" "$ART/go-test-absensi.json"; do
    if [[ ! -s "$f" ]]; then problems+=" $(basename "$f"):tidak-ada"; continue; fi
    read -r p fl <<<"$(go_json_counts "$f")"
    tp=$((tp + p)); tf=$((tf + fl))
  done
  if [[ -s "$ART/vitest.json" ]]; then
    tp=$((tp + $(jq -r '.numPassedTests // 0' "$ART/vitest.json"))); tf=$((tf + $(jq -r '.numFailedTests // 0' "$ART/vitest.json")))
  else
    problems+=" vitest.json:tidak-ada"
  fi
  [[ "$rc" != 0 ]] && problems+=" make-test:exit-$rc"
  [[ "$tf" -gt 0 ]] && problems+=" tes-gagal:$tf"
  notes+="tes ${tp} lulus/${tf} gagal"

  # e2e (hasil D3a)
  if [[ "$(jq -r '.exit // 1' "$ART/e2e-vertical-slice.json" 2>/dev/null)" != "0" ]]; then problems+=" e2e:tidak-hijau"; fi

  # CI GitHub, atau make ci lokal
  local ci
  ci="$(gh run list --workflow ci.yml --branch main --limit 1 --json status,conclusion -q '.[0] | "\(.status)/\(.conclusion)"' 2>/dev/null || true)"
  if [[ "$ci" == "completed/success" ]]; then
    notes+="; CI main hijau"
  elif [[ "${DOD_RUN_CI:-0}" == "1" ]]; then
    if make -s -C "$ROOT" ci >"$ART/make-ci.log" 2>&1; then notes+="; CI ${ci:-tak-terjangkau}, make ci lokal hijau"
    else problems+=" make-ci:gagal"; fi
  else
    problems+=" CI:${ci:-tak-terjangkau}(jalankan DOD_RUN_CI=1)"
  fi

  # metrics.json segar (24 jam)
  if fresh "$ROOT/docs/laporan/metrics.json" 1440; then notes+="; metrics.json segar"; else problems+=" metrics.json:basi/tidak-ada"; fi

  if [[ -z "$problems" ]]; then record D4 PASS "$notes"; else record D4 FAIL "${problems# }; $notes"; fi
}

# ---------------------------------------------------------------- D5
check_d5() {
  skipped D5 && return
  local problems="" notes="" leaks pii=0 files="" names n_sec pass_sec=0 fail_sec=0 mod f p fl

  # gitleaks seluruh riwayat git (laporan disensor, isi temuan tidak dicetak)
  if command -v gitleaks >/dev/null 2>&1; then
    gitleaks git --no-banner --redact --exit-code 0 --report-format json --report-path "$ART/gitleaks.json" "$ROOT" >/dev/null 2>&1 \
      || gitleaks detect --no-banner --redact --exit-code 0 --report-format json --report-path "$ART/gitleaks.json" --source "$ROOT" >/dev/null 2>&1
    leaks="$(jq 'length' "$ART/gitleaks.json" 2>/dev/null || echo "?")"
    [[ "$leaks" == "0" ]] && notes+="gitleaks 0" || problems+=" gitleaks:${leaks}"
  else
    problems+=" gitleaks:tidak-terpasang"
  fi

  # grep PII: berkas terlacak + isi diff belum di-commit (hanya jumlah & nama berkas)
  local pat="$ART/.pii-patterns.clean"
  grep -vE '^[[:space:]]*(#|$)' "$ROOT/.agent/pii-patterns.txt" >"$pat" 2>/dev/null || true
  if [[ -s "$pat" ]]; then
    files="$(git -C "$ROOT" grep -lIE -f "$pat" -- . ':!.agent' ':!*.lock' 2>/dev/null | tr '\n' ' ')"
    local diffhits
    diffhits="$(git -C "$ROOT" diff HEAD -- . ':!.agent' 2>/dev/null | grep -E '^\+' | grep -cE -f "$pat" 2>/dev/null || true)"
    [[ -n "$files" ]] && pii=$((pii + $(wc -w <<<"$files")))
    pii=$((pii + ${diffhits:-0}))
    [[ "$pii" == 0 ]] && notes+="; grep PII kosong" || problems+=" PII:${pii}(${files% })"
    rm -f "$pat"
  else
    problems+=" pii-patterns.txt:tidak-ada"
  fi

  # TestSecurity_*: daftar dan hasil (termasuk tes integrasi lewat heavy.sh)
  names="$(grep -rhoE 'func TestSecurity_[A-Za-z0-9_]+' "$ROOT/backend" "$ROOT/absensi" --include='*_test.go' 2>/dev/null | sed 's/func //' | sort -u)"
  n_sec="$(grep -c . <<<"$names" || true)"
  if [[ "${n_sec:-0}" -eq 0 ]]; then
    problems+=" TestSecurity_*:0-ditemukan"
  else
    for mod in backend absensi; do
      f="$ART/go-test-integration-security-$mod.json"
      if [[ "$DOD_FAST" != "1" ]]; then
        (cd "$ROOT/$mod" && bash "$ROOT/scripts/agent/heavy.sh" go test -tags integration -count=1 -json -run '^TestSecurity_' ./... >"$f" 2>/dev/null) || true
      fi
      [[ -s "$f" ]] || continue
      read -r p fl <<<"$(jq -rs '[.[] | select(.Test != null and (.Test | test("^TestSecurity_")) and (.Test | contains("/") | not))] as $t |
        "\([$t[] | select(.Action == "pass")] | length) \([$t[] | select(.Action == "fail")] | length)"' "$f" 2>/dev/null || echo "0 0")"
      pass_sec=$((pass_sec + p)); fail_sec=$((fail_sec + fl))
    done
    printf '%s\n' "$names" >"$ART/test-security-list.txt"
    if [[ "$fail_sec" -gt 0 || "$pass_sec" -lt "$n_sec" ]]; then
      problems+=" TestSecurity_*:${pass_sec}/${n_sec}-lulus,${fail_sec}-gagal"
    else
      notes+="; TestSecurity_* ${pass_sec}/${n_sec} lulus"
    fi
  fi
  if [[ -z "$problems" ]]; then record D5 PASS "${notes#; }"; else record D5 FAIL "${problems# }${notes:+; ${notes#; }}"; fi
}

# ---------------------------------------------------------------- D6
check_d6() {
  skipped D6 && return
  local problems="" notes="" f pdf pptx size slides hidden script out
  for f in README.md docs/ops/deploy.md docs/ops/manual-steps.md docs/ops/nginx-existing.conf.example docs/laporan/RUBRIK.md; do
    [[ -s "$ROOT/$f" ]] || problems+=" ${f}:tidak-ada"
  done
  pdf="$(find "$ROOT" -maxdepth 4 -name 'Tugas_Kelompok3_*.pdf' -not -path '*/node_modules/*' 2>/dev/null | head -1)"
  pptx="$(find "$ROOT" -maxdepth 4 -name 'Tugas_Kelompok3_*.pptx' -not -path '*/node_modules/*' 2>/dev/null | head -1)"
  if [[ -n "$pdf" ]]; then
    size="$(wc -c <"$pdf" | tr -d ' ')"
    [[ "$size" -le 5242880 ]] && notes+="PDF $(basename "$pdf")" || problems+=" PDF>5MB"
  else
    problems+=" laporan-PDF:tidak-ada"
  fi
  if [[ -n "$pptx" ]]; then
    size="$(wc -c <"$pptx" | tr -d ' ')"
    slides="$(unzip -Z1 "$pptx" 2>/dev/null | grep -cE '^ppt/slides/slide[0-9]+\.xml$' || true)"
    hidden="$(unzip -p "$pptx" 'ppt/slides/slide*.xml' 2>/dev/null | grep -c 'show="0"' || true)"
    [[ "$size" -le 15728640 ]] || problems+=" PPTX>15MB"
    [[ "${slides:-0}" -ge 1 && "${slides:-0}" -le 15 ]] || problems+=" slide:${slides:-0}(harap 1..15)"
    [[ "${hidden:-0}" -eq 0 ]] || problems+=" slide-hidden:${hidden}"
    notes+="; PPTX ${slides} slide"
  else
    problems+=" slide-PPTX:tidak-ada"
  fi
  # Diagram ter-render: setiap .drawio punya PNG.
  local missing_png=0 d base
  for d in "$ROOT"/docs/diagrams/*.drawio; do
    [[ -e "$d" ]] || continue
    base="$(basename "$d" .drawio)"
    [[ -s "$ROOT/docs/diagrams/png/$base.png" ]] || missing_png=$((missing_png + 1))
  done
  [[ "$missing_png" -eq 0 ]] && notes+="; diagram ter-render" || problems+=" diagram-belum-render:${missing_png}"
  # Pemeriksa dokumen (bila ada)
  if [[ -f "$ROOT/docs/tools/package.json" ]]; then
    for script in check:report check:claims check:refs; do
      if jq -e --arg s "$script" '.scripts[$s]' "$ROOT/docs/tools/package.json" >/dev/null 2>&1; then
        out="$ART/docs-${script#check:}.log"
        if [[ ! -f "$ROOT/docs/tools/check-${script#check:}.mjs" ]]; then
          problems+=" ${script}:check-${script#check:}.mjs-belum-ada"
          continue
        fi
        if npm --prefix "$ROOT/docs/tools" run -s "$script" >"$out" 2>&1; then
          notes+="; ${script} OK"
        else
          local src=$? nerr
          nerr="$(grep -c 'ERROR' "$out" 2>/dev/null || true)"
          problems+=" ${script}:exit-${src}(${nerr:-0} ERROR, log artifacts/$(basename "$out"))"
        fi
      fi
    done
  fi
  if [[ -z "$problems" ]]; then record D6 PASS "${notes#; }"; else record D6 FAIL "${problems# }${notes:+; ${notes#; }}"; fi
}

# ---------------------------------------------------------------- D7
check_d7() {
  skipped D7 && return
  local problems="" notes="" me total bad trailers ahead mr="$ROOT/docs/MORNING_REPORT.md" sec
  if git -C "$ROOT" rev-parse --git-dir >/dev/null 2>&1; then
    me="$(git -C "$ROOT" config user.email || true)"
    total="$(git -C "$ROOT" rev-list --count HEAD 2>/dev/null || echo 0)"
    bad="$(git -C "$ROOT" log --format='%ae' 2>/dev/null | grep -vcxF "${me:-__tanpa_email__}" || true)"
    trailers="$(git -C "$ROOT" log --format='%B' 2>/dev/null | grep -ciE '^(Co-Authored-By|Claude-Session|Generated-By|Generated):|Generated (with|by) .*Claude' || true)"
    [[ "${bad:-0}" -eq 0 ]] || problems+=" commit-bukan-user:${bad}/${total}"
    [[ "${trailers:-0}" -eq 0 ]] || problems+=" trailer-atribusi:${trailers}"
    ahead="$(git -C "$ROOT" rev-list --count origin/main..main 2>/dev/null || echo '?')"
    [[ "$ahead" == "0" ]] && notes+="main terdorong" || problems+=" main-belum-terdorong:${ahead}"
    notes+="; ${total} commit atas nama user"
  else
    problems+=" bukan-repo-git"
  fi
  if [[ -s "$mr" ]]; then
    for sec in "status" "cara menjalankan" "langkah manual" "keputusan" "placeholder" "blocked"; do
      grep -qi "$sec" "$mr" || problems+=" MORNING_REPORT:tanpa-'${sec}'"
    done
  else
    problems+=" MORNING_REPORT:tidak-ada"
  fi
  if [[ -z "$problems" ]]; then record D7 PASS "${notes#; }"; else record D7 FAIL "${problems# }${notes:+; ${notes#; }}"; fi
}

skipped D1 || check_d1
skipped D2 || check_d2
check_d3a
check_d3b
check_d4
check_d5
check_d6
check_d7

# ---------------------------------------------------------------- tabel
printf '\n%-5s | %-16s | %s\n' "Cek" "Status" "Catatan"
printf '%s\n' "------+------------------+----------------------------------------------"
fail=0
skip=0
json="["
for i in "${!ROW_ID[@]}"; do
  printf '%-5s | %-16s | %s\n' "${ROW_ID[$i]}" "${ROW_STATUS[$i]}" "${ROW_NOTE[$i]}"
  [[ "${ROW_STATUS[$i]}" == "FAIL" ]] && fail=1
  [[ "${ROW_STATUS[$i]}" == "SKIP" ]] && skip=1
  json+="$(jq -nc --arg id "${ROW_ID[$i]}" --arg st "${ROW_STATUS[$i]}" --arg n "${ROW_NOTE[$i]}" '{id:$id,status:$st,note:$n}'),"
done
json="${json%,}]"
jq -n --argjson rows "$json" --arg at "$(date -u +%FT%TZ)" '{generated_at:$at, rows:$rows}' >"$ART/dod.json" 2>/dev/null || true
echo
echo "Ringkasan JSON: artifacts/dod.json"
if [[ "$fail" == 1 ]]; then exit 1; fi
if [[ "$skip" == 1 ]]; then exit 3; fi
exit 0
