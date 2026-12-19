package verifications

import "testing"

func TestPublicSendPurposeClosedAllowlist(t *testing.T) {
	for _, purpose := range []string{
		PurposeLogin, PurposeMFA, PurposePasswordReset,
		PurposeSignup, PurposeContactBinding,
	} {
		if got := PublicSendPurpose("  " + purpose + " "); got != purpose {
			t.Fatalf("PublicSendPurpose(%q) = %q, want %q", purpose, got, purpose)
		}
	}
	for _, value := range []string{"", PurposeGeneral, PurposeMFASetup, PurposeContactVerification, "admin", "../../etc/passwd"} {
		if got := PublicSendPurpose(value); got != PurposeGeneral {
			t.Fatalf("PublicSendPurpose(%q) = %q, want general", value, got)
		}
	}
}

func TestPurposeMatches(t *testing.T) {
	tests := []struct {
		name     string
		stored   string
		required string
		want     bool
	}{
		{name: "same flow", stored: PurposePasswordReset, required: PurposePasswordReset, want: true},
		{name: "different flow", stored: PurposeLogin, required: PurposePasswordReset, want: false},
		{name: "stored case normalized", stored: " LOGIN ", required: PurposeLogin, want: true},
		{name: "empty required defaults general", stored: PurposeGeneral, want: true},
		{name: "legacy empty matches general", stored: "", required: PurposeGeneral, want: true},
		{name: "legacy empty cannot reset", stored: "", required: PurposePasswordReset, want: false},
		{name: "legacy empty cannot login", stored: "", required: PurposeLogin, want: false},
		{name: "legacy empty cannot bind", stored: "", required: PurposeContactBinding, want: false},
		{name: "legacy empty cannot verify management contact", stored: "", required: PurposeContactVerification, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PurposeMatches(tt.stored, tt.required); got != tt.want {
				t.Fatalf("PurposeMatches(%q, %q) = %v, want %v", tt.stored, tt.required, got, tt.want)
			}
		})
	}
}
