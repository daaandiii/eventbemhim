# Keputusan: tambalan kecil backend siap produksi (17-10-2026)

- `RegistrationRefund.decision_note` hanya diisi untuk status `declined` (alasan "tidak dikembalikan", wajib di `refunds.note`). Untuk `completed` tetap `null`: catatan itu catatan transfer panitia (contoh di panel: "transfer ke rekening peserta, ...") yang bisa memuat data rekening, dan tes integrasi lama memastikan catatan itu tidak sampai ke peserta.
- `payment_under_review` = ada attempt dengan `needs_review` terbuka dan status bukan PAID/REFUND (sama dengan `payment.View.UnderReview`), tidak dibatasi ke `heldReasons`.
- Journey: registrasi `pending_payment` dengan pembayaran ditinjau tetap `awaiting_payment`, reason `payment_under_review`, `next_action` none (juga bila hold sudah lewat). Untuk kode lain, `pay`/`register_again` diganti none selama ditinjau.
- Pemilihan attempt (regview dan `payment.LatestForRegistration`): attempt yang mengonfirmasi, lalu attempt yang ditinjau, lalu attempt aktif, lalu yang terbaru.
