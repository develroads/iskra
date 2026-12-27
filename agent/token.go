package agent

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"strconv"

	"github.com/develroads/iskra"
)

// A plan token, so that what is confirmed is what was shown: what a destructive command's --plan
// run prints, and what the same line from an agent must carry to run. It binds the command's path and every word of
// the line (AppendCanon: the mode ladder's and the effects' flags left out) under the program's key, until it
// expires. The version is 2: 1 left out the values of flags bound to no variable, and the words a Pick took out.
//
//	p2.<expiry, unix seconds>.<HMAC-SHA256(key, "iskra plan token 2" 0 expiry 0 canon), its first 16 bytes in hex>
//
// The key is the program's (a file only its user reads); a token says nothing secret, and a process that can read
// the key can make one, as it could run the line itself: the token keeps an agent's run to what its plan showed, it
// does not authenticate anyone.

// TokenLife is how long a token printed now is good for (seconds).
const TokenLife = 600

const tokenPrefix = "p2."

// tokenLen is a token's longest form (p2., 19 digits, a dot, 32 hex).
const tokenLen = len(tokenPrefix) + 19 + 1 + 32

// AppendToken appends the token for c's line under key, good until expires (unix seconds).
func AppendToken(b []byte, key *[32]byte, expires int64, c *iskra.Ctx) []byte {
	var mac [16]byte
	tokenMAC(&mac, key, expires, c)
	b = append(b, tokenPrefix...)
	b = strconv.AppendInt(b, expires, 10)
	b = append(b, '.')
	const hx = "0123456789abcdef"
	for _, x := range mac {
		b = append(b, hx[x>>4], hx[x&15])
	}
	return b
}

// parseToken reads a token's two fields: false for anything but p2., 1-19 digits without a leading zero (a positive
// int64), a dot and 32 lower-case hex.
func parseToken(s string, expires *int64, mac *[16]byte) bool {
	if len(s) > tokenLen || len(s) < len(tokenPrefix)+1+1+32 || s[:len(tokenPrefix)] != tokenPrefix {
		return false
	}
	s = s[len(tokenPrefix):]
	n := len(s) - 33
	if s[n] != '.' || n < 1 || n > 19 || s[0] == '0' {
		return false
	}
	var v uint64
	for i := 0; i < n; i++ {
		ch := s[i]
		if ch < '0' || ch > '9' {
			return false
		}
		v = v*10 + uint64(ch-'0')
		if v > 1<<63-1 {
			return false
		}
	}
	h := s[n+1:]
	for i := 0; i < 16; i++ {
		a, b := unhex(h[2*i]), unhex(h[2*i+1])
		if a < 0 || b < 0 {
			return false
		}
		mac[i] = byte(a<<4 | b)
	}
	*expires = int64(v)
	return true
}

func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	}
	return -1
}

// CheckToken checks tok against c's line, key and now: "" when it is the token a --plan run of this line printed
// and has not expired, else why not.
func CheckToken(tok string, key *[32]byte, now int64, c *iskra.Ctx) string {
	var exp int64
	var got, want [16]byte
	if key == nil {
		return "no key to check it against"
	}
	if !parseToken(tok, &exp, &got) {
		return "not a plan token"
	}
	if now > exp {
		return "expired"
	}
	if exp-now > TokenLife {
		return "not a plan token" // no token this program printed lives longer
	}
	tokenMAC(&want, key, exp, c)
	if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		return "printed for another line"
	}
	return ""
}

func tokenMAC(out *[16]byte, key *[32]byte, expires int64, c *iskra.Ctx) {
	m := hmac.New(sha256.New, key[:])
	var tmp [512]byte
	b := append(tmp[:0], "iskra plan token 2\x00"...)
	b = strconv.AppendInt(b, expires, 10)
	b = append(b, 0)
	b = AppendCanon(b, c)
	m.Write(b)
	var sum [32]byte
	copy(out[:], m.Sum(sum[:0]))
}

// skipRole: the flags a token does not bind (how a line is shown and answered, not what it does).
func skipRole(r iskra.Role) bool {
	return r == iskra.RoleJSON || r == iskra.RolePlain || r == iskra.RoleNoInput || r == iskra.RoleYes ||
		r == iskra.RolePlan || r == iskra.RoleToken
}

// AppendCanon appends c's line as a token binds it: the command's path, then the line's words as they were given,
// without the flags that say how it is shown and answered (--json, --yes, --plan, --plan-token and the like). So
// whatever a command reads of its line is bound: a flag's value whether or not it is bound to a variable, a word a Pick
// took out, the order. The same line written another way (--app=web, --app web) is another line. What the line only
// names is not bound: a file, standard input (-), the environment.
func AppendCanon(b []byte, c *iskra.Ctx) []byte {
	return c.AppendLine(c.AppendPath(b), dropped)
}

func dropped(f *iskra.Flag) bool { return skipRole(f.Role) }
