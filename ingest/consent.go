package ingest

import (
	"net/http"

	"app/pkg/brand"
	"app/pkg/events"
)

// ConsentMode mirrors sites.consent_mode in the app database.
type ConsentMode string

const (
	// Cookieless never recognizes visitors across days.
	Cookieless ConsentMode = "cookieless"
	// ConsentRequired recognizes visitors once the page reports consent.
	ConsentRequired ConsentMode = "consent"
	// FullRecognition recognizes visitors unless they deny or send GPC,
	// for shops outside consent-first jurisdictions.
	FullRecognition ConsentMode = "full"
)

// consent is the visitor's answer as the page reports it. Until the banner
// is answered it stays undecided.
type consent uint8

const (
	consentUndecided consent = iota
	consentGranted
	consentDenied
)

func consentOf(answer *bool) consent {
	switch {
	case answer == nil:
		return consentUndecided
	case *answer:
		return consentGranted
	}

	return consentDenied
}

// consentSignal is what one request says about recognition. Senders that
// cannot carry the first-party cookie at all, such as OrbCommerce's
// credentials: "omit", send the zero value and are never recognized.
type consentSignal struct {
	answer        consent
	carriesCookie bool
}

// recognition is what a request may do with the visitor cookie.
type recognition uint8

const (
	awaitConsent     recognition = iota // neither read nor touch the cookie
	recognizeVisitor                    // Tier 2: read or issue the cookie
	forgetVisitor                       // expire the cookie if there is one
)

// recognition applies the site's consent mode to the visitor's answer.
// A denial and Global Privacy Control always win.
func (s *Site) recognition(answer consent, gpc bool) recognition {
	switch {
	case answer == consentDenied, gpc, s.Consent == Cookieless:
		return forgetVisitor
	case s.Consent == FullRecognition, s.Consent == ConsentRequired && answer == consentGranted:
		return recognizeVisitor
	}

	return awaitConsent
}

// recognize settles the visit's consent level and what to answer about the
// visitor cookie. Tier 1 visits keep VisitorID zero and never get a cookie.
func (s *Server) recognize(r *http.Request, v *visit, signal consentSignal) {
	if !signal.carriesCookie {
		return
	}

	cookie, _ := r.Cookie(brand.VisitorCookie)
	switch v.site.recognition(signal.answer, r.Header.Get("Sec-GPC") == "1") {
	case forgetVisitor:
		v.expireCookie = cookie != nil
	case recognizeVisitor:
		v.visitorCookie = visitorCookieValue(cookie)
		v.visitor = s.opts.Identity.Visitor(v.site.ID, v.visitorCookie)
		v.consent = events.Full
	}
}

// answerCookie writes the consent outcome. A revocation never waits for
// storage, so it goes out even when the batch is refused; a cookie is only
// issued for a visitor whose events were stored.
func (v *visit) answerCookie(w http.ResponseWriter, stored bool) {
	switch {
	case v.expireCookie:
		http.SetCookie(w, hostOnlyCookie("", -1))
	case v.visitorCookie != "" && stored:
		http.SetCookie(w, hostOnlyCookie(v.visitorCookie, visitorCookieAge))
	}
}

const visitorCookieAge = 365 * 24 * 60 * 60

// visitorCookieValue keeps the browser's id when it is well-formed and
// issues a new one otherwise.
func visitorCookieValue(cookie *http.Cookie) string {
	if cookie != nil && validVisitorCookie(cookie.Value) {
		return cookie.Value
	}

	return NewVisitorCookie()
}

// hostOnlyCookie has no Domain attribute: served through the shop's own
// /s/* route it is first-party, which keeps Safari ITP from capping it to
// seven days.
func hostOnlyCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     brand.VisitorCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}
