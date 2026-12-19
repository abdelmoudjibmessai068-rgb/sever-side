package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword(hash, "correct-horse-battery-staple") {
		t.Fatal("expected valid password to verify")
	}
	if VerifyPassword(hash, "wrong-password") {
		t.Fatal("expected wrong password to fail verification")
	}
}

func TestCSRFCookieAndFormValidation(t *testing.T) {
	okHandler := CSRF(false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// GET issues CSRF cookie.
	getReq := httptest.NewRequest(http.MethodGet, "/login", nil)
	getRec := httptest.NewRecorder()
	okHandler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d", getRec.Code)
	}
	cookies := getRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected CSRF cookie on GET")
	}
	csrfCookie := cookies[0]

	// POST without token is rejected with 403.
	badPost := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("email=a@b.com"))
	badPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badPost.AddCookie(csrfCookie)
	badRec := httptest.NewRecorder()
	okHandler.ServeHTTP(badRec, badPost)
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF token, got %d", badRec.Code)
	}

	// POST with matching form token succeeds.
	form := url.Values{CSRFFormField: {csrfCookie.Value}}
	goodPost := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	goodPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	goodPost.AddCookie(csrfCookie)
	goodRec := httptest.NewRecorder()
	okHandler.ServeHTTP(goodRec, goodPost)
	if goodRec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid CSRF token, got %d", goodRec.Code)
	}
}
