package netutil

import "testing"

func TestParseCURLBashAndCmd(t *testing.T) {
	bashCmd := `curl 'https://cdn.example.com/hls/master.m3u8?k=1' \
  -H 'Referer: https://player.example.com/' \
  -H 'User-Agent: CustomUA/2.0' \
  -b 'sid=abc123; theme=dark' \
  -x 'socks5://127.0.0.1:1080' \
  --compressed`

	parsed, err := ParseCURL(bashCmd)
	if err != nil {
		t.Fatalf("ParseCURL bash failed: %v", err)
	}
	if parsed.URL != "https://cdn.example.com/hls/master.m3u8?k=1" {
		t.Fatalf("unexpected URL: %q", parsed.URL)
	}
	if parsed.Headers["Referer"] != "https://player.example.com/" {
		t.Fatalf("missing Referer: %+v", parsed.Headers)
	}
	if parsed.Headers["Cookie"] != "sid=abc123; theme=dark" {
		t.Fatalf("missing Cookie: %+v", parsed.Headers)
	}
	if parsed.ProxyURL != "socks5://127.0.0.1:1080" {
		t.Fatalf("missing ProxyURL: %q", parsed.ProxyURL)
	}

	cmdWin := `curl ^"https://example.com/stream?a=1^&b=2^" ^
  -H ^"Referer: https://example.com/^"`
	p2, err := ParseCURL(cmdWin)
	if err != nil {
		t.Fatalf("ParseCURL windows cmd failed: %v", err)
	}
	if p2.URL != "https://example.com/stream?a=1&b=2" || p2.Headers["Referer"] != "https://example.com/" {
		t.Fatalf("unexpected Windows cURL parse result: %+v", p2)
	}
}
