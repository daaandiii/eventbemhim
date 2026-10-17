package mailer

import (
	"errors"
	"strconv"
	"strings"

	gomail "github.com/wneessen/go-mail"
)

// Klasifikasi kegagalan kirim SMTP (BL-74). go-mail menandai galat sementara
// lewat SendError.IsTemp() (balasan 4xx), tetapi IsTemp juga false untuk galat
// jaringan tanpa kode SMTP, jadi kode balasan 5xx tetap diperiksa eksplisit.
//
// Hanya penolakan 5xx yang jelas khusus penerima (kode status lanjutan
// RFC 3463 untuk alamat atau kotak surat tujuan) yang dianggap alamat ditolak:
// email itu tidak diulang dan tidak masuk DLQ. Penolakan 5xx lain (pengirim
// ditolak, kebijakan, kuota penyedia, relay) bisa menimpa semua email, jadi
// tidak dibuang diam-diam: tanpa retry, pesan masuk DLQ (alarm monitor) dan
// dikirim ulang operator setelah penyebabnya dibereskan. Tanpa kode status
// lanjutan, 5xx dianggap penolakan umum (mis. "550 relay not permitted" dan
// "550 no such user" tidak bisa dibedakan).

// failKind adalah jenis kegagalan kirim.
type failKind int

const (
	failTemporary failKind = iota // 4xx, jaringan, timeout: dicoba ulang
	failRejected                  // 5xx alamat/kotak surat penerima: suppressed/rejected
	failPermanent                 // 5xx lain: tanpa retry, ke DLQ
)

// smtpFailure adalah ringkasan SendError yang menentukan klasifikasi.
type smtpFailure struct {
	Stage    gomail.SendErrReason
	Code     int    // kode balasan SMTP (0 = bukan balasan server)
	Enhanced string // kode status lanjutan, mis. 5.1.1 ("" = server tidak mendukung)
	Temp     bool
}

// recipientStatus: kode status lanjutan RFC 3463 yang khusus alamat atau kotak
// surat tujuan. 5.1.7/5.1.8 (alamat pengirim) dan 5.1.0 (tidak spesifik)
// sengaja tidak termasuk.
var recipientStatus = map[string]bool{
	"5.1.1": true, "5.1.2": true, "5.1.3": true, "5.1.4": true, "5.1.6": true, "5.1.10": true,
	"5.2.1": true,
}

// failureOf mengambil SendError dari galat transport (boleh terbungkus
// errors.Join atau fmt.Errorf %w). false bila bukan SendError.
func failureOf(err error) (smtpFailure, bool) {
	var se *gomail.SendError
	if !errors.As(err, &se) || se == nil {
		return smtpFailure{}, false
	}
	return smtpFailure{Stage: se.Reason, Code: se.ErrorCode(), Enhanced: se.EnhancedStatusCode(), Temp: se.IsTemp()}, true
}

// classify menentukan jenis kegagalan.
func (f smtpFailure) classify() failKind {
	if f.Temp || f.Code < 500 || f.Code > 599 {
		return failTemporary
	}
	switch f.Stage {
	case gomail.ErrSMTPRcptTo, gomail.ErrSMTPData, gomail.ErrSMTPDataClose:
		if recipientStatus[f.Enhanced] {
			return failRejected
		}
	}
	return failPermanent
}

// summary adalah ringkasan kode tanpa teks server (untuk log).
func (f smtpFailure) summary() string {
	parts := []string{"smtp " + strconv.Itoa(f.Code)}
	if f.Enhanced != "" {
		parts = append(parts, f.Enhanced)
	}
	parts = append(parts, strings.ReplaceAll(f.Stage.String(), " ", "_"))
	return strings.Join(parts, " ")
}

// classifySend mengklasifikasi galat transport (bukan SendError = sementara).
func classifySend(err error) (failKind, smtpFailure) {
	f, ok := failureOf(err)
	if !ok {
		return failTemporary, f
	}
	return f.classify(), f
}
