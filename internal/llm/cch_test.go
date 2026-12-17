package llm

import (
	"strings"
	"testing"
)

func TestXXH64KnownVectors(t *testing.T) {
	// Reference values from the xxHash test suite.
	if got := xxh64(nil, 0); got != 0xEF46DB3751D8E999 {
		t.Errorf("empty = %x", got)
	}
	if got := xxh64([]byte("abc"), 0); got != 0x44BC2CF5AD770999 {
		t.Errorf("abc = %x", got)
	}
	long := []byte(strings.Repeat("0123456789abcdef", 8))
	if xxh64(long, 1) == xxh64(long, 2) {
		t.Error("seed ignored")
	}
}

func TestNormalizeCCHDropsMaxTokensAndModel(t *testing.T) {
	in := []byte(`{"model":"claude-x","max_tokens":10,"system":[{"text":"a"}],"stream":true}`)
	got, ok := normalizeCCH(in)
	if !ok || string(got) != `{"model":"","system":[{"text":"a"}],"stream":true}` {
		t.Fatalf("got %q ok=%v", got, ok)
	}
	in = []byte(`{"system":"s","max_tokens":10}`) // trailing member takes the preceding comma
	if got, _ := normalizeCCH(in); string(got) != `{"system":"s"}` {
		t.Fatalf("got %q", got)
	}
}

func TestBillingHeaderSigned(t *testing.T) {
	h := claudeBillingHeader("hello, how are you today?", "req_1", "p-id", 2, 3)
	want := "x-anthropic-billing-header: cc_version=" + ClaudeCLIVersion + "." + claudeFingerprint("hello, how are you today?") +
		"; cc_entrypoint=cli; cch=00000; cc_prev_req=req_1; cc_prompt_id=p-id; cc_turn_origin=human; cc_prompt_index=2; cc_turn_index=3;"
	if h != want {
		t.Fatalf("got  %s\nwant %s", h, want)
	}
	body := []byte(`{"model":"m","system":[{"type":"text","text":"` + h + `"}],"max_tokens":5}`)
	signed := signClaudeBody(body)
	if strings.Contains(string(signed), "cch=00000") || len(signed) != len(body) {
		t.Fatalf("not signed: %s", signed)
	}
	// max_tokens and model do not take part in the hash
	other := []byte(strings.Replace(strings.Replace(string(body), `"m"`, `"other"`, 1), `"max_tokens":5`, `"max_tokens":99`, 1))
	if a, b := cchOf(signed), cchOf(signClaudeBody(other)); a != b {
		t.Errorf("cch differs: %s %s", a, b)
	}
}

func TestClaudeFingerprint(t *testing.T) {
	// sha256("59cf53e54c78" + "o" + "h" + "o" + "2.1.351")[:3], computed outside Go
	if got := claudeFingerprint("hello, how are you today?"); got != "0b9" {
		t.Errorf("fingerprint = %s", got)
	}
}

func cchOf(b []byte) string {
	i := strings.Index(string(b), "cch=")
	return string(b[i+4 : i+9])
}
