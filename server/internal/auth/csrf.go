package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
)

const (
	CSRFCookieName = "docsign_csrf"
	CSRFFormField  = "_csrf"
	CSRFHeaderName = "X-CSRF-Token"
	maxBodyBytes   = 11 << 20
)

const csrfCtxKey ctxKey = 2

func CSRFToken(ctx context.Context) string {
	tok, _ := ctx.Value(csrfCtxKey).(string)
	return tok
}

// CSRF protects state-changing requests (POST, PUT, PATCH, DELETE) using a double-submit
// cookie paired with a hidden form field or X-CSRF-Token header.
func CSRF(secure bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := ""
			if c, err := r.Cookie(CSRFCookieName); err == nil && len(c.Value) >= 32 {
				token = c.Value
			}
			if token == "" {
				var err error
				token, err = RandomToken()
				if err != nil {
					http.Error(w, "internal error", http.StatusInternalServerError)
					return
				}
				http.SetCookie(w, &http.Cookie{
					Name:     CSRFCookieName,
					Value:    token,
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
					Secure:   secure,
				})
			}

			r = r.WithContext(context.WithValue(r.Context(), csrfCtxKey, token))

			if isUnsafeMethod(r.Method) {
				submitted := r.Header.Get(CSRFHeaderName)
				if submitted == "" {
					var parseErr error
					if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
						r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
						parseErr = r.ParseMultipartForm(10 << 20)
					} else {
						parseErr = r.ParseForm()
					}
					var maxErr *http.MaxBytesError
					if errors.As(parseErr, &maxErr) {
						http.Error(w, "request body too large (max 10 MB)", http.StatusRequestEntityTooLarge)
						return
					}
					submitted = r.FormValue(CSRFFormField)
				}
				if len(submitted) == 0 || subtle.ConstantTimeCompare([]byte(token), []byte(submitted)) != 1 {
					http.Error(w, "invalid or missing CSRF token", http.StatusForbidden)
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isUnsafeMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}
