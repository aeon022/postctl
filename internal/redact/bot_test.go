package redact

import (
	"strings"
	"testing"
)

func TestTelegramPathToken(t *testing.T) {
	got := Secrets(`Post "https://api.telegram.org/bot123456:AAbb_cc-dd/sendMessage": timeout`)
	if strings.Contains(got, "AAbb") || !strings.Contains(got, "/botREDACTED/sendMessage") {
		t.Fatal(got)
	}
}
