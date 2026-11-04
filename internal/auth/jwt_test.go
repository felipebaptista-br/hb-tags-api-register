package auth

import (
	"testing"
	"time"
)

func TestIssueAndParseToken(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	now := time.Unix(1_700_000_000, 0)
	token, err := IssueToken(secret, "user-1", now)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := ParseToken(secret, token, now.Add(time.Hour))
	if err != nil || sub != "user-1" {
		t.Fatalf("sub %q err %v", sub, err)
	}
	if _, err := ParseToken(secret, token, now.Add(tokenTTL+time.Second)); err == nil {
		t.Fatal("expected expired token to fail")
	}
	if _, err := ParseToken("xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", token, now); err == nil {
		t.Fatal("expected forged secret to fail")
	}
}
