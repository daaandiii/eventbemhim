package payment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/daaandiii/eventbemhim/backend/internal/idfmt"
	"github.com/daaandiii/eventbemhim/backend/internal/payment/tripay"
)

// BL-65: estimasi biaya mengikuti minimum_fee/maximum_fee kanal.
func TestEstimateFeeBounds(t *testing.T) {
	cases := []struct {
		name   string
		ch     Channel
		amount int64
		want   int64
	}{
		{"QRIS flat + persen", Channel{FeeFlat: 750, FeePercent: 0.7}, 25000, 925},
		{"galat float tidak menambah rupiah", Channel{FeePercent: 1.1}, 10000, 110},
		{"minimum dibebankan ke peserta", Channel{FeePercent: 3, MinFee: 1000}, 10000, 1000},
		{"di atas minimum", Channel{FeePercent: 3, MinFee: 1000}, 100000, 3000},
		{"minimum tidak berlaku bila merchant ikut menanggung", Channel{FeePercent: 3, MinFee: 1000, MerchantFee: true}, 10000, 300},
		{"maksimum", Channel{FeePercent: 3, MaxFee: 2000}, 100000, 2000},
		{"maksimum juga saat merchant ikut menanggung", Channel{FeePercent: 3, MaxFee: 2000, MerchantFee: true}, 100000, 2000},
		{"peserta tidak menanggung biaya", Channel{MinFee: 1000}, 10000, 0},
		{"flat VA", Channel{FeeFlat: 4250}, 25000, 4250},
		{"tanpa amount hanya flat", Channel{FeeFlat: 750, FeePercent: 0.7}, 0, 750},
	}
	for _, c := range cases {
		if got := EstimateFee(c.ch, c.amount); got != c.want {
			t.Errorf("%s: EstimateFee = %d, mau %d", c.name, got, c.want)
		}
	}
}

func TestViewChannelsFeeBounds(t *testing.T) {
	c := Config{ShortExpiry: 45 * time.Minute, LongExpiry: 120 * time.Minute}
	v := c.ViewChannels([]Channel{
		{Code: "SHOPEEPAY", Name: "ShopeePay", Group: "E-Wallet", FeePercent: 3, MinFee: 1000, MaxFee: 5000},
		{Code: "BRIVA", Name: "BRI VA", Group: "Virtual Account", FeeFlat: 4250},
	}, 10000)
	if v[0].FeeCustomerIDR == nil || *v[0].FeeCustomerIDR != 1000 || v[0].FeeMinimumIDR == nil || *v[0].FeeMinimumIDR != 1000 ||
		v[0].FeeMaximumIDR == nil || *v[0].FeeMaximumIDR != 5000 {
		t.Fatalf("ShopeePay = %+v", v[0])
	}
	b, _ := json.Marshal(v[1])
	for _, k := range []string{`"fee_minimum_idr":null`, `"fee_maximum_idr":null`, `"fee_customer_idr":4250`} {
		if !strings.Contains(string(b), k) {
			t.Fatalf("JSON %s tanpa %s", b, k)
		}
	}
}

// Pemetaan kanal Tripay: minimum_fee/maximum_fee dan fee_merchant.
func TestTripayProviderMapsFeeBounds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":[
			{"group":"E-Wallet","code":"SHOPEEPAY","name":"ShopeePay","fee_merchant":{"flat":0,"percent":"0"},
			 "fee_customer":{"flat":0,"percent":"3.00"},"minimum_fee":"1000","maximum_fee":null,"active":true},
			{"group":"E-Wallet","code":"DANA","name":"DANA","fee_merchant":{"flat":0,"percent":"1.5"},
			 "fee_customer":{"flat":0,"percent":"1.5"},"minimum_fee":1000,"maximum_fee":5000,"active":true}]}`))
	}))
	defer srv.Close()
	p := &TripayProvider{C: tripay.New(srv.URL, "T1", "k", "p", nil)}
	chs, err := p.Channels(context.Background())
	if err != nil || len(chs) != 2 {
		t.Fatalf("channels: %v %+v", err, chs)
	}
	if chs[0].MinFee != 1000 || chs[0].MaxFee != 0 || chs[0].MerchantFee {
		t.Fatalf("SHOPEEPAY = %+v", chs[0])
	}
	if chs[1].MinFee != 1000 || chs[1].MaxFee != 5000 || !chs[1].MerchantFee {
		t.Fatalf("DANA = %+v", chs[1])
	}
	// Biaya dibagi dengan merchant: minimum tidak dibebankan ke peserta.
	if got := EstimateFee(chs[1], 10000); got != 150 {
		t.Fatalf("DANA 10.000 = %d", got)
	}
}

// BL-65: total belum final selama CREATING; BL-58: under_review hanya untuk yang belum lunas.
func TestViewTotalPendingAndUnderReview(t *testing.T) {
	v := View{Status: StatusCreating, Amount: 25000}
	v.fillContract()
	if !v.TotalPending || v.TotalIDR != 25000 || v.UnderReview {
		t.Fatalf("CREATING = %+v", v)
	}
	fee := int64(925)
	v = View{Status: StatusUnpaid, Amount: 25000, FeeCustomer: &fee, needsReview: true}
	v.fillContract()
	if v.TotalPending || v.TotalIDR != 25925 || !v.UnderReview {
		t.Fatalf("UNPAID ditinjau = %+v", v)
	}
	v = View{Status: StatusPaid, Amount: 25000, needsReview: true}
	v.fillContract()
	if v.UnderReview || v.TotalPending {
		t.Fatalf("PAID ditinjau tidak ditampilkan ke peserta: %+v", v)
	}
	b, _ := json.Marshal(View{Status: StatusCreating})
	for _, k := range []string{`"total_pending":`, `"under_review":`} {
		if !strings.Contains(string(b), k) {
			t.Fatalf("JSON tanpa %s: %s", k, b)
		}
	}
}

func TestRecheckDelay(t *testing.T) {
	cases := map[time.Duration]time.Duration{
		0:                recheckMin,
		10 * time.Minute: recheckMin,
		time.Hour:        20 * time.Minute,
		3 * time.Hour:    time.Hour,
		24 * time.Hour:   recheckMax,
		71 * time.Hour:   recheckMax,
	}
	for age, want := range cases {
		if got := recheckDelay(age); got != want {
			t.Errorf("recheckDelay(%v) = %v, mau %v", age, got, want)
		}
	}
}

func TestReconcileDue(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, idfmt.WIB)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	ptr := func(v time.Time) *time.Time { return &v }
	cases := []struct {
		name   string
		now    time.Time
		last   *time.Time
		failed bool
		want   bool
	}{
		{"belum pernah", at("2026-10-17 03:00"), nil, false, true},
		{"sudah jalan hari ini", at("2026-10-17 09:00"), ptr(at("2026-10-17 05:00")), false, false},
		{"terakhir kemarin, belum jam target", at("2026-10-17 04:59"), ptr(at("2026-10-16 05:01")), false, false},
		{"terakhir kemarin, lewat jam target", at("2026-10-17 05:00"), ptr(at("2026-10-16 05:01")), false, true},
		{"worker mati saat jam target", at("2026-10-17 20:00"), ptr(at("2026-10-16 05:00")), false, true},
		{"gagal < 1 jam lalu", at("2026-10-17 05:30"), ptr(at("2026-10-17 05:00")), true, false},
		{"gagal >= 1 jam lalu diulang", at("2026-10-17 06:01"), ptr(at("2026-10-17 05:00")), true, true},
	}
	for _, c := range cases {
		if got := reconcileDue(c.now, 5, c.last, c.failed); got != c.want {
			t.Errorf("%s: reconcileDue = %v, mau %v", c.name, got, c.want)
		}
	}
}

func TestReconcileScheduleFromEnv(t *testing.T) {
	sc, notes := ReconcileScheduleFromEnv(envOf(nil))
	if !sc.Enabled || sc.Hour != DefaultReconcileHour || sc.Days != DefaultReconcileDays || len(notes) != 0 {
		t.Fatalf("bawaan = %+v %v", sc, notes)
	}
	sc, _ = ReconcileScheduleFromEnv(envOf(map[string]string{"PAYMENT_RECONCILE_HOUR": " OFF "}))
	if sc.Enabled {
		t.Fatal("off harus mematikan jadwal")
	}
	sc, notes = ReconcileScheduleFromEnv(envOf(map[string]string{"PAYMENT_RECONCILE_HOUR": "23", "PAYMENT_RECONCILE_DAYS": "7"}))
	if !sc.Enabled || sc.Hour != 23 || sc.Days != 7 || len(notes) != 0 {
		t.Fatalf("23/7 = %+v %v", sc, notes)
	}
	sc, notes = ReconcileScheduleFromEnv(envOf(map[string]string{"PAYMENT_RECONCILE_HOUR": "24", "PAYMENT_RECONCILE_DAYS": "30"}))
	if sc.Hour != DefaultReconcileHour || sc.Days != DefaultReconcileDays || len(notes) != 2 {
		t.Fatalf("tidak valid = %+v %v", sc, notes)
	}
}

func TestReviewRequestNormalize(t *testing.T) {
	if r, err := (ReviewRequest{Action: " RECHECK ", Note: "abaikan"}).Normalize(); err != nil || r.Action != ReviewActionRecheck || r.Note != "" {
		t.Fatalf("recheck: %+v %v", r, err)
	}
	for _, a := range []string{ReviewActionAccept, ReviewActionRefund, ReviewActionDismiss} {
		if _, err := (ReviewRequest{Action: a, Note: "  "}).Normalize(); !isCode(err, "NOTE_REQUIRED") {
			t.Fatalf("%s tanpa catatan: %v", a, err)
		}
		if _, err := (ReviewRequest{Action: a, Note: strings.Repeat("x", 501)}).Normalize(); !isCode(err, "NOTE_REQUIRED") {
			t.Fatalf("%s catatan panjang: %v", a, err)
		}
		if r, err := (ReviewRequest{Action: a, Note: " dicek di dasbor Tripay "}).Normalize(); err != nil || r.Note != "dicek di dasbor Tripay" {
			t.Fatalf("%s: %+v %v", a, r, err)
		}
	}
	if _, err := (ReviewRequest{Action: "cancel", Note: "x"}).Normalize(); !isCode(err, "INVALID_ACTION") {
		t.Fatalf("aksi tidak dikenal: %v", err)
	}
}

func isCode(err error, code string) bool {
	var de *Error
	return errors.As(err, &de) && de.Code == code
}

func TestReviewActionsAndLabels(t *testing.T) {
	if got := reviewActions(StatusUnpaid, "tripay", false, true); !slices.Equal(got, []string{"recheck", "accept", "refund", "dismiss"}) {
		t.Fatalf("UNPAID = %v", got)
	}
	if got := reviewActions(StatusPaid, "tripay", false, true); !slices.Equal(got, []string{"recheck", "dismiss"}) {
		t.Fatalf("PAID = %v", got)
	}
	if got := reviewActions(StatusExpired, ProviderManual, false, true); !slices.Equal(got, []string{"dismiss"}) {
		t.Fatalf("manual = %v", got)
	}
	if got := reviewActions(StatusUnpaid, "tripay", true, true); !slices.Equal(got, []string{"dismiss"}) {
		t.Fatalf("simulasi = %v", got)
	}
	if got := reviewActions(StatusUnpaid, "tripay", false, false); len(got) != 0 {
		t.Fatalf("sudah diputuskan = %v", got)
	}
	for reason := range reviewRank {
		if reviewReasonLabels[reason] == "" {
			t.Errorf("alasan %s tanpa label", reason)
		}
	}
	for _, r := range []string{ResolutionAccepted, ResolutionRefund, ResolutionDismissed, ResolutionProviderPaid, ResolutionProviderExpired} {
		if resolutionLabels[r] == "" {
			t.Errorf("penyelesaian %s tanpa label", r)
		}
	}
	for _, r := range append(slices.Clone(heldReasons), recheckReasons...) {
		if _, ok := reviewRank[r]; !ok {
			t.Errorf("alasan %s tidak punya peringkat", r)
		}
	}
	// Nominal tidak cocok tidak boleh tertimpa tanda ringan dari create.
	if reviewRank[ReviewAmountMismatch] <= reviewRank[ReviewCreateAmountMismatch] {
		t.Fatal("peringkat amount_mismatch harus di atas create_amount_mismatch")
	}
}

func TestReviewQueryParse(t *testing.T) {
	c := reviewCursor{At: time.Date(2026, 10, 17, 5, 0, 0, 123, time.UTC), ID: "0192a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"}
	got, err := decodeReviewCursor(c.encode())
	if err != nil || !got.At.Equal(c.At) || got.ID != c.ID {
		t.Fatalf("cursor: %+v %v", got, err)
	}
	if _, err := decodeReviewCursor("bukan-base64!"); err == nil {
		t.Fatal("cursor rusak harus ditolak")
	}
	req := httptest.NewRequest("GET", "/x?state=resolved&limit=10&event_id="+c.ID, nil)
	q, ok := parseReviewQuery(req)
	if !ok || q.State != ReviewStateResolved || q.Limit != 10 || q.EventID != c.ID {
		t.Fatalf("query: %+v %v", q, ok)
	}
	for _, raw := range []string{"state=semua", "limit=0", "limit=201", "event_id=x", "cursor=xx!yy"} {
		if _, ok := parseReviewQuery(httptest.NewRequest("GET", "/x?"+raw, nil)); ok {
			t.Errorf("%s harus ditolak", raw)
		}
	}
}

func TestAmountsDiffer(t *testing.T) {
	total, fee := int64(29250), int64(0)
	l := reconLocal{Amount: 25000, TotalAmount: &total, FeeMerchant: &fee}
	ok := Txn{TotalAmount: 29250, FeeCustomer: 4250, HasAmounts: true}
	if amountsDiffer(l, ok) {
		t.Fatal("nominal sama dianggap beda")
	}
	if !amountsDiffer(l, Txn{TotalAmount: 29750, FeeCustomer: 4250, HasAmounts: true}) {
		t.Fatal("total berbeda harus terdeteksi")
	}
	if !amountsDiffer(l, Txn{TotalAmount: 29250, FeeCustomer: 4250, FeeMerchant: 500, HasAmounts: true}) {
		t.Fatal("biaya merchant berbeda harus terdeteksi")
	}
	if amountsDiffer(l, Txn{TotalAmount: 1}) {
		t.Fatal("tanpa nominal dari Tripay tidak dibandingkan")
	}
	if !merchantRefPattern.MatchString(NewMerchantRef()) || merchantRefPattern.MatchString("INV-123") {
		t.Fatal("pola merchant_ref")
	}
}
