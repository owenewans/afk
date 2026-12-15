package llm

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/bits"
	"sort"
	"unicode/utf16"
)

// Claude Code's billing header and body signature, ported from CLIProxyAPI
//   - computeFingerprint, generateBillingHeaderWithTurn:
//     internal/runtime/executor/claude_executor_cloaking.go
//   - signAnthropicMessagesBody, normalizeClaudeCCHInput (the JSON scanner):
//     internal/runtime/executor/claude_signing.go
// The first-party OAuth path always signs (claudeCCHSigningEnabled).

const (
	claudeFingerprintSalt        = "59cf53e54c78"
	claudeCCHSeed         uint64 = 0x4D659218E32A3268
	claudeCCHDigits              = 5
)

// claudeBillingHeader is system block 0: cc_version carries a 3-char hash of
// characters 4, 7 and 20 of the first user message.
func claudeBillingHeader(firstUserText string) string {
	units := utf16.Encode([]rune(firstUserText))
	var sampled [3]uint16
	for i, idx := range [...]int{4, 7, 20} {
		sampled[i] = '0'
		if idx < len(units) {
			sampled[i] = units[idx]
		}
	}
	sum := sha256.Sum256([]byte(claudeFingerprintSalt + string(utf16.Decode(sampled[:])) + ClaudeCLIVersion))
	return "x-anthropic-billing-header: cc_version=" + ClaudeCLIVersion + "." + hex.EncodeToString(sum[:])[:3] +
		"; cc_entrypoint=" + ClaudeEntrypoint + "; cch=00000;"
}

// signClaudeBody replaces the 00000 placeholder in the billing header with
// the xxHash64 of the normalized body (model values emptied, max_tokens
// removed), exactly as Claude Code does.
func signClaudeBody(body []byte) []byte {
	i := bytes.Index(body, []byte("cch=00000;"))
	if i < 0 {
		return body
	}
	off := i + len("cch=")
	norm, ok := normalizeCCH(body)
	if !ok {
		return body
	}
	cch := fmt.Sprintf("%05x", xxh64(norm, claudeCCHSeed)&0xFFFFF)
	out := bytes.Clone(body)
	copy(out[off:off+claudeCCHDigits], cch)
	return out
}

func newUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// --- normalization (claude_signing.go claudeCCHJSONScanner) ---

type cchEdit struct{ start, end int }

type cchMember struct {
	start, end, commaBefore, commaAfter int
	excluded                            bool
}

type cchScanner struct {
	body  []byte
	pos   int
	edits []cchEdit
}

func normalizeCCH(body []byte) ([]byte, bool) {
	s := &cchScanner{body: body}
	if s.value(true) != nil {
		return nil, false
	}
	s.ws()
	if s.pos != len(body) {
		return nil, false
	}
	sort.Slice(s.edits, func(i, j int) bool { return s.edits[i].start < s.edits[j].start })
	out := make([]byte, 0, len(body))
	last := 0
	for _, e := range s.edits {
		if e.start < last || e.end > len(body) {
			return nil, false
		}
		out = append(out, body[last:e.start]...)
		last = e.end
	}
	return append(out, body[last:]...), true
}

var errCCH = fmt.Errorf("cch: bad json")

func (s *cchScanner) value(collect bool) error {
	s.ws()
	if s.pos >= len(s.body) {
		return errCCH
	}
	switch s.body[s.pos] {
	case '{':
		return s.object(collect)
	case '[':
		return s.array(collect)
	case '"':
		_, _, err := s.str()
		return err
	}
	start := s.pos
	for s.pos < len(s.body) {
		switch s.body[s.pos] {
		case ',', '}', ']', ' ', '\t', '\r', '\n':
			if s.pos == start {
				return errCCH
			}
			return nil
		}
		s.pos++
	}
	if s.pos == start {
		return errCCH
	}
	return nil
}

func (s *cchScanner) object(collect bool) error {
	s.pos++
	s.ws()
	if s.eat('}') {
		return nil
	}
	var members []cchMember
	commaBefore := -1
	for {
		s.ws()
		ms := s.pos
		ks, ke, err := s.str()
		if err != nil {
			return err
		}
		s.ws()
		if !s.eat(':') {
			return errCCH
		}
		s.ws()
		key := string(s.body[ks:ke])
		excluded := collect && (key == `"max_tokens"` || key == `"fallbacks"` || key == `"fallback_credit_token"`)
		if collect && key == `"model"` && s.pos < len(s.body) && s.body[s.pos] == '"' {
			vs, ve, err := s.str()
			if err != nil {
				return err
			}
			s.edit(vs+1, ve-1)
		} else if err := s.value(collect && !excluded); err != nil {
			return err
		}
		me := s.pos
		s.ws()
		commaAfter := -1
		if s.eat(',') {
			commaAfter = s.pos - 1
		}
		members = append(members, cchMember{ms, me, commaBefore, commaAfter, excluded})
		if commaAfter >= 0 {
			commaBefore = commaAfter
			continue
		}
		if !s.eat('}') {
			return errCCH
		}
		break
	}
	if collect {
		for start := 0; start < len(members); {
			if !members[start].excluded {
				start++
				continue
			}
			end := start
			for end+1 < len(members) && members[end+1].excluded {
				end++
			}
			switch {
			case end+1 < len(members):
				s.edit(members[start].start, members[end].commaAfter+1)
			case start > 0 && end > start:
				s.edit(members[start].start, members[end].end)
			case start > 0:
				s.edit(members[start].commaBefore, members[end].end)
			default:
				s.edit(members[start].start, members[end].end)
			}
			start = end + 1
		}
	}
	return nil
}

func (s *cchScanner) array(collect bool) error {
	s.pos++
	s.ws()
	if s.eat(']') {
		return nil
	}
	for {
		if err := s.value(collect); err != nil {
			return err
		}
		s.ws()
		if s.eat(',') {
			continue
		}
		if !s.eat(']') {
			return errCCH
		}
		return nil
	}
}

func (s *cchScanner) str() (int, int, error) {
	if s.pos >= len(s.body) || s.body[s.pos] != '"' {
		return 0, 0, errCCH
	}
	start := s.pos
	s.pos++
	for s.pos < len(s.body) {
		switch s.body[s.pos] {
		case '\\':
			s.pos += 2
		case '"':
			s.pos++
			return start, s.pos, nil
		default:
			s.pos++
		}
	}
	return 0, 0, errCCH
}

func (s *cchScanner) edit(a, b int) {
	if a < b {
		s.edits = append(s.edits, cchEdit{a, b})
	}
}

func (s *cchScanner) ws() {
	for s.pos < len(s.body) {
		switch s.body[s.pos] {
		case ' ', '\t', '\r', '\n':
			s.pos++
		default:
			return
		}
	}
}

func (s *cchScanner) eat(c byte) bool {
	if s.pos < len(s.body) && s.body[s.pos] == c {
		s.pos++
		return true
	}
	return false
}

// --- xxHash64 ---

const (
	xp1 uint64 = 11400714785074694791
	xp2 uint64 = 14029467366897019727
	xp3 uint64 = 1609587929392839161
	xp4 uint64 = 9650029242287828579
	xp5 uint64 = 2870177450012600261
)

func xround(acc, in uint64) uint64 { return bits.RotateLeft64(acc+in*xp2, 31) * xp1 }
func xmerge(acc, v uint64) uint64  { return (acc^xround(0, v))*xp1 + xp4 }

func xxh64(b []byte, seed uint64) uint64 {
	n := len(b)
	var h uint64
	if n >= 32 {
		v1, v2, v3, v4 := seed+xp1+xp2, seed+xp2, seed, seed-xp1
		for len(b) >= 32 {
			v1 = xround(v1, binary.LittleEndian.Uint64(b[0:]))
			v2 = xround(v2, binary.LittleEndian.Uint64(b[8:]))
			v3 = xround(v3, binary.LittleEndian.Uint64(b[16:]))
			v4 = xround(v4, binary.LittleEndian.Uint64(b[24:]))
			b = b[32:]
		}
		h = bits.RotateLeft64(v1, 1) + bits.RotateLeft64(v2, 7) + bits.RotateLeft64(v3, 12) + bits.RotateLeft64(v4, 18)
		h = xmerge(h, v1)
		h = xmerge(h, v2)
		h = xmerge(h, v3)
		h = xmerge(h, v4)
	} else {
		h = seed + xp5
	}
	h += uint64(n)
	for ; len(b) >= 8; b = b[8:] {
		h ^= xround(0, binary.LittleEndian.Uint64(b))
		h = bits.RotateLeft64(h, 27)*xp1 + xp4
	}
	if len(b) >= 4 {
		h ^= uint64(binary.LittleEndian.Uint32(b)) * xp1
		h = bits.RotateLeft64(h, 23)*xp2 + xp3
		b = b[4:]
	}
	for _, c := range b {
		h ^= uint64(c) * xp5
		h = bits.RotateLeft64(h, 11) * xp1
	}
	h ^= h >> 33
	h *= xp2
	h ^= h >> 29
	h *= xp3
	h ^= h >> 32
	return h
}
