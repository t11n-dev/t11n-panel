package auth

import "testing"

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := VerifyPassword("correct horse", h); !ok {
		t.Fatal("expected match")
	}
	if ok, _ := VerifyPassword("wrong", h); ok {
		t.Fatal("expected mismatch")
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, 1e9)
	l.Fail("ip")
	if l.Blocked("ip") {
		t.Fatal("blocked too early")
	}
	l.Fail("ip")
	if !l.Blocked("ip") {
		t.Fatal("expected block")
	}
	l.Reset("ip")
	if l.Blocked("ip") {
		t.Fatal("reset did not clear")
	}
}
