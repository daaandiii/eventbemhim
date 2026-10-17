package regview

import "testing"

func TestInstructionsJSON(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"nil", nil, "[]"},
		{"null JSON", []byte("null"), "[]"},
		{"objek", []byte(`{"a":1}`), "[]"},
		{"rusak", []byte(`[`), "[]"},
		{"array kosong", []byte(`[]`), "[]"},
		{"array", []byte(`[{"title":"ATM BRI","steps":["Masukkan kartu"]}]`), `[{"title":"ATM BRI","steps":["Masukkan kartu"]}]`},
	}
	for _, c := range cases {
		if got := string(instructionsJSON(c.in)); got != c.want {
			t.Errorf("%s: dapat %s, harap %s", c.name, got, c.want)
		}
	}
}
