package utils

import (
	"net/http"
	"time"
)

type CookieOptions struct {
	Name     string
	Value    string
	Domain   string
	Path     string
	MaxAge   int
	Expires  time.Time
	SameSite http.SameSite
	Secure   bool
}

func SetHTTPOnlyCookie(w http.ResponseWriter, opts CookieOptions) {
	path := opts.Path
	if path == "" {
		path = "/"
	}

	sameSite := opts.SameSite
	if sameSite == 0 {
		sameSite = http.SameSiteLaxMode
	}

	http.SetCookie(w, &http.Cookie{
		Name:     opts.Name,
		Value:    opts.Value,
		Domain:   opts.Domain,
		Path:     path,
		MaxAge:   opts.MaxAge,
		Expires:  opts.Expires,
		HttpOnly: true,
		SameSite: sameSite,
		Secure:   opts.Secure,
	})
}

func ClearHTTPOnlyCookie(w http.ResponseWriter, name, domain string, secure bool) {
	SetHTTPOnlyCookie(w, CookieOptions{
		Name:    name,
		Value:   "",
		Domain:  domain,
		Path:    "/",
		MaxAge:  -1,
		Expires: time.Unix(0, 0),
		Secure:  secure,
	})
}
