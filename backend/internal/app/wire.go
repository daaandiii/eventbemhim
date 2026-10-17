// Package app merangkai rute semua paket domain ke Registrar.
package app

import (
	"github.com/daaandiii/eventbemhim/backend/internal/admin"
	"github.com/daaandiii/eventbemhim/backend/internal/attendance"
	"github.com/daaandiii/eventbemhim/backend/internal/auditapi"
	"github.com/daaandiii/eventbemhim/backend/internal/auth"
	"github.com/daaandiii/eventbemhim/backend/internal/certificate"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/events"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
	"github.com/daaandiii/eventbemhim/backend/internal/ledger"
	"github.com/daaandiii/eventbemhim/backend/internal/notify"
	"github.com/daaandiii/eventbemhim/backend/internal/ops"
	"github.com/daaandiii/eventbemhim/backend/internal/org"
	"github.com/daaandiii/eventbemhim/backend/internal/payment"
	"github.com/daaandiii/eventbemhim/backend/internal/registration"
	"github.com/daaandiii/eventbemhim/backend/internal/stream"
	"github.com/daaandiii/eventbemhim/backend/internal/webhooks"
)

// Routes memanggil Register milik setiap paket domain.
func Routes(r *httpx.Registrar, d deps.Deps) {
	auth.Register(r, d)
	org.Register(r, d)
	admin.Register(r, d)
	events.Register(r, d)
	registration.Register(r, d)
	registration.RegisterWalkins(r, d) // pendaftaran di tempat (BL-47, jalur B)
	payment.Register(r, d)
	ledger.Register(r, d)
	webhooks.Register(r, d)
	attendance.Register(r, d)
	certificate.Register(r, d)
	auditapi.Register(r, d)
	stream.Register(r, d)
	ops.Register(r, d)
	notify.Register(r, d) // status email per pendaftaran dan kirim ulang email tiket (BL-41, jalur C)
}
