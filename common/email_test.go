package common

import "testing"

func TestParseSMTPRecipientsNormalizesAddresses(t *testing.T) {
	recipients, err := parseSMTPRecipients("Alice <alice@example.com>; bob@example.com")
	if err != nil {
		t.Fatalf("parse recipients: %v", err)
	}
	if len(recipients) != 2 || recipients[0] != "alice@example.com" || recipients[1] != "bob@example.com" {
		t.Fatalf("unexpected recipients: %#v", recipients)
	}
}

func TestParseSMTPRecipientsRejectsHeaderInjection(t *testing.T) {
	if _, err := parseSMTPRecipients("victim@example.com\r\nBcc: attacker@example.com"); err == nil {
		t.Fatal("expected header injection recipient to be rejected")
	}
}
