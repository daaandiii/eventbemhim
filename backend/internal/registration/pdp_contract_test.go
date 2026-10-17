package registration

import (
	"encoding/base64"
	"strings"
	"testing"
	"uuid"

	"github.com/daaandiii/eventbemhim/backend/internal/authn"
	"github.com/daaandiii/eventbemhim/backend/internal/deps"
	"github.com/daaandiii/eventbemhim/backend/internal/notify"
)

// email_enc di payload user.erased dibuat api (handler hapus akun) dan dibuka
// worker notify. Label turunan kunci keduanya harus sama; bila berbeda, email
// konfirmasi penghapusan selalu masuk DLQ ("email_enc tidak bisa dibuka").
func TestErasedEmailContractWithNotify(t *testing.T) {
	keyHex := strings.Repeat("ab", 32)
	t.Setenv("AUTH_CODE_KEY", keyHex)
	master, err := authn.ParseKey("AUTH_CODE_KEY", keyHex)
	if err != nil {
		t.Fatal(err)
	}
	uid := uuid.New()
	const email = "budi@gmail.com"

	// Jalur handler erase: kunci dari loadEraseKey lalu authn.Seal.
	key := loadEraseKey(deps.Deps{})
	if key == nil {
		t.Fatal("loadEraseKey nil dengan AUTH_CODE_KEY valid")
	}
	sealed, err := authn.Seal(key, []byte(email), []byte(uid.String()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := notify.OpenErasedEmail(master, uid, base64.RawURLEncoding.EncodeToString(sealed))
	if err != nil || got != email {
		t.Fatalf("handler -> notify: got %q err %v", got, err)
	}

	// Helper SealErasedEmail -> notify, dan sebaliknya.
	enc, err := SealErasedEmail(master, uid, email)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := notify.OpenErasedEmail(master, uid, enc); err != nil || got != email {
		t.Fatalf("SealErasedEmail -> notify: got %q err %v", got, err)
	}
	enc2, err := notify.SealErasedEmail(master, uid, email)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := OpenErasedEmail(master, uid, enc2); err != nil || got != email {
		t.Fatalf("notify -> OpenErasedEmail: got %q err %v", got, err)
	}
}
