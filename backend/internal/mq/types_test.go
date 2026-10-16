package mq

import (
	"errors"
	"fmt"
	"testing"
)

func TestPermanent(t *testing.T) {
	base := errors.New("payload rusak")
	err := fmt.Errorf("handler: %w", Permanent(base))
	if !IsPermanent(err) || !errors.Is(err, base) {
		t.Fatal("Permanent harus terdeteksi dan membungkus error asli")
	}
	if IsPermanent(base) || Permanent(nil) != nil {
		t.Fatal("error biasa bukan permanent")
	}
}
