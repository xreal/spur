package ingest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math/bits"
	"net/netip"
	"sync/atomic"
	"time"
)

// Identity derives the ids Spur stores instead of anything identifying.
//
// Tier 1: session_id = SipHash64(daily_salt, site_id || ip || user_agent).
// The salt is random, lives only in this process and is replaced at every
// UTC midnight; the previous one is kept one more day only so sessions that
// span midnight keep their id. Neither is ever persisted or logged, so once
// a salt is dropped nobody, Spur included, can recompute or link its ids.
//
// Tier 2: visitor_id = SipHash64(visitor_key, site_id || spur_vid cookie),
// with a stable key so a consented visitor is recognized across days.
type Identity struct {
	salts      atomic.Pointer[salts]
	visitorKey [2]uint64
}

type salts struct {
	current, previous [2]uint64
	hasPrevious       bool
}

// NewIdentity keys Tier 2 ids with visitorSecret. Without one the key is
// random: ids then change on restart, which beats a key anyone can derive.
func NewIdentity(visitorSecret []byte) *Identity {
	id := &Identity{visitorKey: randomKey()}
	if len(visitorSecret) > 0 {
		sum := sha256.Sum256(visitorSecret)
		id.visitorKey = [2]uint64{binary.LittleEndian.Uint64(sum[0:8]), binary.LittleEndian.Uint64(sum[8:16])}
	}
	id.salts.Store(&salts{current: randomKey()})

	return id
}

func randomKey() [2]uint64 {
	var b [16]byte
	_, _ = rand.Read(b[:])

	return [2]uint64{binary.LittleEndian.Uint64(b[0:8]), binary.LittleEndian.Uint64(b[8:16])}
}

// Rotate starts a new salt day.
func (id *Identity) Rotate() {
	old := id.salts.Load()
	id.salts.Store(&salts{current: randomKey(), previous: old.current, hasPrevious: true})
}

// RunRotation rotates at every UTC midnight until ctx ends.
func (id *Identity) RunRotation(ctx context.Context) {
	for {
		now := time.Now().UTC()
		midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)

		select {
		case <-ctx.Done():
			return
		case <-time.After(midnight.Sub(now)):
			id.Rotate()
		}
	}
}

// Session returns the session id under today's salt and, after a rotation,
// under yesterday's, so the caller can continue a session that is known.
func (id *Identity) Session(site uint32, ip netip.Addr, userAgent string) (today, yesterday uint64, rotated bool) {
	if len(userAgent) > maxUserAgent {
		userAgent = userAgent[:maxUserAgent]
	}

	var stack [20 + maxUserAgent]byte
	msg := binary.LittleEndian.AppendUint32(stack[:0], site)
	ip16 := ip.As16()
	msg = append(msg, ip16[:]...)
	msg = append(msg, userAgent...)

	s := id.salts.Load()
	today = sipHash(s.current[0], s.current[1], msg)
	if s.hasPrevious {
		yesterday = sipHash(s.previous[0], s.previous[1], msg)
	}

	return today, yesterday, s.hasPrevious
}

func (id *Identity) Visitor(site uint32, cookie string) uint64 {
	var stack [4 + visitorCookieLen]byte
	msg := binary.LittleEndian.AppendUint32(stack[:0], site)
	msg = append(msg, cookie...)

	return sipHash(id.visitorKey[0], id.visitorKey[1], msg)
}

const visitorCookieLen = 32

// NewVisitorCookie is 128 random bits: the cookie names a browser, it does
// not describe it.
func NewVisitorCookie() string {
	var b [visitorCookieLen / 2]byte
	_, _ = rand.Read(b[:])

	return hex.EncodeToString(b[:])
}

func validVisitorCookie(value string) bool {
	if len(value) != visitorCookieLen {
		return false
	}
	_, err := hex.DecodeString(value)

	return err == nil
}

// sipHash is SipHash-2-4: a fast keyed PRF, so whoever lacks the key can
// neither predict nor invert it. Keyed with the daily salt, the session id
// of an IP and user agent is unlinkable once the salt is gone.
func sipHash(k0, k1 uint64, p []byte) uint64 {
	v0 := k0 ^ 0x736f6d6570736575
	v1 := k1 ^ 0x646f72616e646f6d
	v2 := k0 ^ 0x6c7967656e657261
	v3 := k1 ^ 0x7465646279746573
	tail := uint64(len(p)) << 56

	round := func() {
		v0 += v1
		v1 = bits.RotateLeft64(v1, 13)
		v1 ^= v0
		v0 = bits.RotateLeft64(v0, 32)
		v2 += v3
		v3 = bits.RotateLeft64(v3, 16)
		v3 ^= v2
		v0 += v3
		v3 = bits.RotateLeft64(v3, 21)
		v3 ^= v0
		v2 += v1
		v1 = bits.RotateLeft64(v1, 17)
		v1 ^= v2
		v2 = bits.RotateLeft64(v2, 32)
	}

	for ; len(p) >= 8; p = p[8:] {
		m := binary.LittleEndian.Uint64(p)
		v3 ^= m
		round()
		round()
		v0 ^= m
	}
	for i, b := range p {
		tail |= uint64(b) << (8 * i)
	}

	v3 ^= tail
	round()
	round()
	v0 ^= tail
	v2 ^= 0xff
	round()
	round()
	round()
	round()

	return v0 ^ v1 ^ v2 ^ v3
}
