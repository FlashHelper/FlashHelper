package domain

import (
	"strings"
	"testing"
)

func TestMessageValidationAndHashPreserveText(t *testing.T) {
	for _, text := range []string{" text \r\n", "To\u0300a H2", strings.Repeat("Đ", 2000)} {
		if err := ValidateMessageText(text); err != nil {
			t.Fatal(err)
		}
	}
	for _, text := range []string{"", " \t\n\r", strings.Repeat("Đ", 2001), "bad\x00text", string([]byte{255})} {
		if err := ValidateMessageText(text); err == nil {
			t.Fatal("invalid text accepted")
		}
	}
	hash := MessageInputHash(1, 10, " text\r\n")
	for _, other := range []string{MessageInputHash(1, 11, " text\r\n"), MessageInputHash(2, 10, " text\r\n"), MessageInputHash(1, 10, "text\r\n"), MessageInputHash(1, 10, " text\n")} {
		if hash == other {
			t.Fatal("different request, assignment or exact text produced the same hash")
		}
	}
	if MessageInputHash(1, 10, "Tòa") == MessageInputHash(1, 10, "To\u0300a") {
		t.Fatal("chat text was silently normalized")
	}
}
