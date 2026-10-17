package events

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/audit"
	"github.com/daaandiii/eventbemhim/backend/internal/db"
	"github.com/daaandiii/eventbemhim/backend/internal/events/contact"
	"github.com/daaandiii/eventbemhim/backend/internal/httpx"
)

// OrgContact (skema OrgContact): kontak cadangan org untuk event yang tidak
// mengisi narahubung sendiri.
type OrgContact struct {
	ContactName     *string   `json:"contact_name"`
	ContactWhatsApp *string   `json:"contact_whatsapp"`
	ContactEmail    *string   `json:"contact_email"`
	GroupLink       *string   `json:"group_link"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// orgContactReq (skema OrgContactUpdate): PUT mengganti keempat kolom;
// field absen, null, atau string kosong berarti dikosongkan.
type orgContactReq struct {
	ContactName     *string `json:"contact_name"`
	ContactWhatsApp *string `json:"contact_whatsapp"`
	ContactEmail    *string `json:"contact_email"`
	GroupLink       *string `json:"group_link"`
}

func (h *handler) loadOrgContact(r *http.Request, q contact.Querier, orgID string, forUpdate bool) (OrgContact, error) {
	sql := `SELECT contact_name, contact_whatsapp, contact_email, group_link, updated_at FROM organizations WHERE id = $1::uuid`
	if forUpdate {
		sql += " FOR UPDATE"
	}
	var c OrgContact
	err := q.QueryRow(r.Context(), sql, orgID).Scan(&c.ContactName, &c.ContactWhatsApp, &c.ContactEmail, &c.GroupLink, &c.UpdatedAt)
	c.UpdatedAt = c.UpdatedAt.UTC()
	return c, err
}

// getOrgContact: GET /orgs/{orgID}/contact.
func (h *handler) getOrgContact(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgIDFrom(r)
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	c, err := h.loadOrgContact(r, h.d.DB.Pool, orgID.String(), false)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "get org contact", err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

// putOrgContact: PUT /orgs/{orgID}/contact (diaudit tanpa nilai kontak).
func (h *handler) putOrgContact(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgIDFrom(r)
	if !ok {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	var req orgContactReq
	if !httpx.DecodeOrProblem(w, r, &req) {
		return
	}
	next := contact.Fields{Name: req.ContactName, WhatsApp: req.ContactWhatsApp, Email: req.ContactEmail, GroupLink: req.GroupLink}
	if err := normalizeContact(&next); err != nil {
		if !h.writeFieldErr(w, r, err) {
			h.internalError(w, r, "validate org contact", err)
		}
		return
	}
	p, actorType := h.principal(r)
	if p == nil {
		httpx.Problem(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk terlebih dahulu.")
		return
	}
	var out OrgContact
	err := h.d.DB.InTx(r.Context(), func(tx *db.Tx) error {
		cur, err := h.loadOrgContact(r, tx, orgID.String(), true)
		if err != nil {
			return err
		}
		changed := contactChanges(contact.Fields{Name: cur.ContactName, WhatsApp: cur.ContactWhatsApp,
			Email: cur.ContactEmail, GroupLink: cur.GroupLink}, next)
		if len(changed) == 0 {
			out = cur
			return nil
		}
		if _, err := tx.Exec(r.Context(), `UPDATE organizations SET contact_name = $2, contact_whatsapp = $3,
			contact_email = $4, group_link = $5, updated_at = now() WHERE id = $1::uuid`,
			orgID.String(), next.Name, next.WhatsApp, next.Email, next.GroupLink); err != nil {
			return err
		}
		oid := orgID
		tx.Audit(audit.Entry{ActorType: actorType, ActorID: p.UserID.String(), SourceSystem: "panel",
			Action: "org.contact_updated", EntityType: "organization", EntityID: orgID.String(), OrgID: &oid,
			Details: map[string]any{"fields": changed}})
		out, err = h.loadOrgContact(r, tx, orgID.String(), false)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Problem(w, r, http.StatusNotFound, "NOT_FOUND", "Organisasi tidak ditemukan.")
		return
	}
	if err != nil {
		h.internalError(w, r, "put org contact", err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// normalizeContact memvalidasi dan menormalkan kolom kontak di tempat.
// String kosong/spasi dianggap kosong (nil).
func normalizeContact(f *contact.Fields) error {
	type rule struct {
		val        **string
		norm       func(string) (string, bool)
		code, text string
	}
	rules := []rule{
		{&f.Name, contact.NormalizeName, "INVALID_CONTACT_NAME", "Nama narahubung 2 sampai 80 karakter."},
		{&f.WhatsApp, contact.NormalizeWhatsApp, "INVALID_CONTACT_WHATSAPP",
			"Nomor WhatsApp harus nomor seluler Indonesia, misalnya 0812 3456 7890 atau +62 812 3456 7890."},
		{&f.Email, contact.NormalizeEmail, "INVALID_CONTACT_EMAIL", "Alamat email narahubung tidak valid."},
		{&f.GroupLink, contact.NormalizeGroupLink, "INVALID_GROUP_LINK",
			"Tautan grup harus alamat lengkap yang diawali https://, maksimal 300 karakter."},
	}
	for _, x := range rules {
		if *x.val == nil {
			continue
		}
		if strings.TrimSpace(**x.val) == "" {
			*x.val = nil
			continue
		}
		v, ok := x.norm(**x.val)
		if !ok {
			return invalid(x.code, x.text)
		}
		*x.val = &v
	}
	return nil
}

func eqStr(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// contactChanges mengembalikan nama kolom kontak yang berubah (untuk audit, tanpa nilai).
func contactChanges(cur, next contact.Fields) []string {
	var out []string
	for _, c := range []struct {
		name string
		a, b *string
	}{
		{"contact_name", cur.Name, next.Name},
		{"contact_whatsapp", cur.WhatsApp, next.WhatsApp},
		{"contact_email", cur.Email, next.Email},
		{"group_link", cur.GroupLink, next.GroupLink},
	} {
		if !eqStr(c.a, c.b) {
			out = append(out, c.name)
		}
	}
	return out
}
