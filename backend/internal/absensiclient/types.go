package absensiclient

import "time"

// PassStatus adalah status pass di mitra.
type PassStatus string

const (
	PassActive  PassStatus = "active"
	PassRevoked PassStatus = "revoked"
	PassErased  PassStatus = "erased"
)

// PassUpsert adalah body PUT /passes/{ticket_ref}. PassCode/ShortCode nil (null) untuk erased.
type PassUpsert struct {
	EventRef   string     `json:"event_ref"`
	PassCode   *string    `json:"pass_code"`
	ShortCode  *string    `json:"short_code"`
	ValidFrom  time.Time  `json:"valid_from"`
	ValidUntil time.Time  `json:"valid_until"`
	Status     PassStatus `json:"status"`
	Version    int64      `json:"version"`
}

// Pass adalah status pass tersimpan di mitra (tanpa kode).
type Pass struct {
	TicketRef         string     `json:"ticket_ref"`
	EventRef          string     `json:"event_ref"`
	Status            PassStatus `json:"status"`
	Version           int64      `json:"version"`
	ValidFrom         time.Time  `json:"valid_from"`
	ValidUntil        time.Time  `json:"valid_until"`
	UsedAt            *time.Time `json:"used_at"`
	UsedByDeviceLabel *string    `json:"used_by_device_label"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// PassUpsertResult adalah respons upsert. Applied=false berarti versi kiriman ≤ versi tersimpan.
type PassUpsertResult struct {
	Pass    Pass `json:"pass"`
	Applied bool `json:"applied"`
	// Created true bila mitra membalas 201 (pass baru). Tidak berasal dari body.
	Created bool `json:"-"`
}

// Pagination mengikuti skema Pagination mitra.
type Pagination struct {
	NextCursor *string `json:"next_cursor"`
	Limit      int     `json:"limit"`
	Total      *int    `json:"total"`
}

// PassList adalah satu halaman pass.
type PassList struct {
	Items      []Pass     `json:"items"`
	Pagination Pagination `json:"pagination"`
}

// ListPassesParams: EventRef wajib; After = ticket_ref terakhir halaman sebelumnya.
type ListPassesParams struct {
	EventRef string
	After    string
	Limit    int
}

// Device adalah perangkat gerbang yang terikat satu event.
type Device struct {
	ID         string     `json:"id"`
	EventRef   string     `json:"event_ref"`
	Label      string     `json:"label"`
	Status     string     `json:"status"` // pending_enroll | active | revoked | expired
	ValidFrom  time.Time  `json:"valid_from"`
	ValidUntil time.Time  `json:"valid_until"`
	RevokedAt  *time.Time `json:"revoked_at"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// DeviceCreate adalah body POST /devices.
type DeviceCreate struct {
	EventRef   string    `json:"event_ref"`
	Label      string    `json:"label"`
	ValidFrom  time.Time `json:"valid_from"`
	ValidUntil time.Time `json:"valid_until"`
}

// DeviceCreated berisi token/kode pemasangan sekali pakai. Jangan di-log.
type DeviceCreated struct {
	Device          Device    `json:"device"`
	EnrollToken     string    `json:"enroll_token"`
	EnrollCode      string    `json:"enroll_code"`
	EnrollExpiresAt time.Time `json:"enroll_expires_at"`
}

// DeviceList adalah satu halaman perangkat.
type DeviceList struct {
	Items      []Device   `json:"items"`
	Pagination Pagination `json:"pagination"`
}

// ListDevicesParams: semua filter opsional.
type ListDevicesParams struct {
	EventRef string
	Status   string
	Cursor   string
	Limit    int
}

// RecentScan adalah satu pemindaian di mitra.
type RecentScan struct {
	ScanID      string    `json:"scan_id"`
	TicketRef   *string   `json:"ticket_ref"`
	EventRef    string    `json:"event_ref"`
	DeviceID    string    `json:"device_id"`
	DeviceLabel string    `json:"device_label"`
	Result      string    `json:"result"` // VALID | ALREADY_RECORDED | DUPLIKAT | SALAH_EVENT | DICABUT | BELUM_DIBUKA | KEDALUWARSA | TIDAK_DIKENAL | INVALID_FORMAT
	Reason      *string   `json:"reason"`
	EntryMethod string    `json:"entry_method"` // qr | short_code | manual
	ScannedAt   time.Time `json:"scanned_at"`
	ReceivedAt  time.Time `json:"received_at"`
}

// WebhookDelivery adalah satu pengiriman webhook mitra → core.
type WebhookDelivery struct {
	ID             string     `json:"id"`
	WebhookID      string     `json:"webhook_id"`
	EventType      string     `json:"event_type"`
	ScanID         string     `json:"scan_id"`
	Status         string     `json:"status"` // pending | retrying | delivered | failed
	Attempts       int        `json:"attempts"`
	NextAttemptAt  *time.Time `json:"next_attempt_at"`
	LastStatusCode *int       `json:"last_status_code"`
	LastError      *string    `json:"last_error"`
	CreatedAt      time.Time  `json:"created_at"`
	DeliveredAt    *time.Time `json:"delivered_at"`
}

// WebhookDeliveryList adalah satu halaman pengiriman webhook.
type WebhookDeliveryList struct {
	Items      []WebhookDelivery `json:"items"`
	Pagination Pagination        `json:"pagination"`
}

// ListDeliveriesParams: semua filter opsional.
type ListDeliveriesParams struct {
	Status string
	Cursor string
	Limit  int
}

// PartnerStatus adalah ringkasan kesehatan mitra.
type PartnerStatus struct {
	Status        string        `json:"status"` // ok | degraded
	Version       string        `json:"version"`
	DB            string        `json:"db"` // ok | down
	PassesTotal   int           `json:"passes_total"`
	PassesActive  int           `json:"passes_active"`
	DevicesActive int           `json:"devices_active"`
	ScansLastHour int           `json:"scans_last_hour"`
	Webhook       WebhookStatus `json:"webhook"`
	CheckedAt     time.Time     `json:"checked_at"`
}

// WebhookStatus adalah antrean webhook mitra.
type WebhookStatus struct {
	Pending       int        `json:"pending"`
	Failed        int        `json:"failed"`
	LastSuccessAt *time.Time `json:"last_success_at"`
	LastFailureAt *time.Time `json:"last_failure_at"`
}

// CheckinRequest adalah body POST /passes/{ticket_ref}/checkin. Reason 5..200 karakter.
type CheckinRequest struct {
	Reason     string     `json:"reason"`
	ScannedAt  *time.Time `json:"scanned_at,omitempty"`
	ActorLabel string     `json:"actor_label,omitempty"`
}

// ScanResult adalah hasil pemindaian/check-in (selalu HTTP 200 dengan field result).
type ScanResult struct {
	Result       string    `json:"result"`
	Reason       *string   `json:"reason"`
	Message      string    `json:"message"`
	Replayed     bool      `json:"replayed"`
	ScanID       string    `json:"scan_id"`
	ClientScanID string    `json:"client_scan_id"`
	TicketRef    *string   `json:"ticket_ref"`
	EventRef     string    `json:"event_ref"`
	EntryMethod  string    `json:"entry_method"`
	ScannedAt    time.Time `json:"scanned_at"`
	ReceivedAt   time.Time `json:"received_at"`
}
