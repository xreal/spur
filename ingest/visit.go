package ingest

import (
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"app/ingest/geo"
	"app/pkg/events"
)

// visit is everything one request says about its visitor. The raw IP is
// used to resolve the location and hash the session, then dropped: it is
// never a field here and never reaches a log line.
type visit struct {
	site     *Site
	received time.Time
	session  uint64
	visitor  uint64
	consent  events.ConsentLevel
	surface  events.Surface
	location geo.Location
	rtt      uint16
	agent    UserAgent
	language string
	ids      []uint64 // dedup keys this request claimed

	// What deliver answers about the visitor cookie: expire it, or issue
	// this value. Neither leaves the browser's cookie alone.
	expireCookie  bool
	visitorCookie string
}

var errBot = errors.New("ingest: automated client")

// aiAssistant is Cloudflare's verified bot category for agents acting on a
// person's request, such as ChatGPT-User.
const aiAssistant = "AI Assistant"

func (s *Server) visit(r *http.Request, site *Site, signal consentSignal) (visit, error) {
	v := visit{site: site, received: s.opts.Now()}

	ip, edge, err := s.clientAddress(r, v.received)
	if err != nil {
		return v, err
	}

	v.location, v.rtt = edge.Location, edge.RTTMillis
	if !edge.IP.IsValid() && s.opts.Geo != nil {
		v.location = s.opts.Geo.Lookup(ip)
	}

	userAgent := r.UserAgent()
	v.agent = s.agents.Parse(userAgent)
	if s.automated(v.agent, edge, v.location.ASN) {
		return v, errBot
	}
	if v.agent.Agent || edge.SignedAgent || edge.BotCategory == aiAssistant || r.Header.Get("Signature-Agent") != "" {
		v.surface = events.Agent
	}

	v.session = s.session(site.ID, ip, userAgent, v.received)
	v.language = language(r.Header.Get("Accept-Language"))
	s.recognize(r, &v, signal)

	return v, nil
}

// clientAddress prefers the signed edge headers, then the socket address
// (or a trusted proxy's X-Forwarded-For).
func (s *Server) clientAddress(r *http.Request, now time.Time) (netip.Addr, EdgeContext, error) {
	if s.opts.Edge != nil {
		edge, err := s.opts.Edge.Verify(r.Header, now)
		switch {
		case err == nil:
			return edge.IP, edge, nil
		case !errors.Is(err, ErrUnsignedEdge) || s.opts.RequireEdge:
			return netip.Addr{}, EdgeContext{}, err
		}
	}

	return s.opts.Proxies.ClientIP(r), EdgeContext{}, nil
}

func (s *Server) automated(agent UserAgent, edge EdgeContext, asn uint32) bool {
	switch {
	case agent.Bot, s.blocked[asn]:
		return true
	case edge.SignedAgent, edge.VerifiedBot && edge.BotCategory == aiAssistant:
		// Cloudflare scores these as bots, but they shop for a person.
		return false
	}

	return edge.VerifiedBot || edge.BotScore > 0 && edge.BotScore < s.opts.BotScoreFloor
}

// session continues yesterday's session id across a salt rotation when
// that session is still live; otherwise today's id starts a new one.
func (s *Server) session(site uint32, ip netip.Addr, userAgent string, now time.Time) uint64 {
	today, yesterday, rotated := s.opts.Identity.Session(site, ip, userAgent)
	if rotated && !s.sessions.Known(today) && s.sessions.Live(yesterday, now) {
		return yesterday
	}

	return today
}

// language keeps the preferred language tag, normalized as "de-DE".
func language(header string) string {
	tag, _, _ := strings.Cut(header, ",")
	tag, _, _ = strings.Cut(tag, ";")
	tag = strings.TrimSpace(tag)
	if tag == "" || tag == "*" || len(tag) > 12 {
		return ""
	}

	lang, region, _ := strings.Cut(tag, "-")
	if region == "" {
		return strings.ToLower(lang)
	}

	return strings.ToLower(lang) + "-" + strings.ToUpper(region)
}

// stamp copies the visit onto an event.
func (v *visit) stamp(e *events.Event) {
	e.SiteID = v.site.ID
	e.SessionID, e.VisitorID, e.Consent = v.session, v.visitor, v.consent
	if v.surface == events.Agent {
		e.Surface = events.Agent
	}
	e.Country, e.Region, e.City = v.location.Country, v.location.Region, v.location.City
	e.ASN, e.ASOrg, e.RTTMillis = v.location.ASN, v.location.ASOrg, v.rtt
	e.Device, e.OS, e.OSVersion = v.agent.Device, v.agent.OS, v.agent.OSVersion
	e.Browser, e.BrowserVersion = v.agent.Browser, v.agent.BrowserVersion
	e.Language = v.language
}
