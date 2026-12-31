package netutil

import (
	"reflect"
	"testing"
)

func TestSplitCLIArgs(t *testing.T) {
	got, err := SplitCLIArgs(`--write-subs --sub-langs "zh-Hans,en" --extractor-args 'youtube:player_client=web' --embed-subs`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{
		"--write-subs",
		"--sub-langs", "zh-Hans,en",
		"--extractor-args", "youtube:player_client=web",
		"--embed-subs",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}

	if _, err := SplitCLIArgs(`--sub-langs "unterminated`); err == nil {
		t.Fatal("expected error for unclosed double quote")
	}
}

func TestParseAndValidateYTDLPArgs(t *testing.T) {
	allowed := `--write-subs --sub-langs "zh-Hans,en" --impersonate chrome -x --audio-format mp3`
	args, err := ParseAndValidateYTDLPArgs(allowed)
	if err != nil {
		t.Fatalf("expected safe args to pass, got %v", err)
	}
	if !HasCLIFlag(args, "-x", "--extract-audio") {
		t.Fatal("expected HasCLIFlag to detect -x")
	}
	if HasCLIFlag(args, "--merge-output-format") {
		t.Fatal("did not expect --merge-output-format to match")
	}

	blockedCases := []string{
		`--exec "rm -rf /"`,
		`--exec=whoami`,
		`--exec-before-download id`,
		`-o /etc/passwd`,
		`--output=/tmp/evil`,
		`-P /tmp`,
		`--paths=/tmp`,
		`--config-location /etc/yt-dlp.conf`,
		`--batch-file /etc/hosts`,
		`-a urls.txt`,
		`--print-to-file title /tmp/x`,
		`-- --exec id`,
	}
	for _, tc := range blockedCases {
		if _, err := ParseAndValidateYTDLPArgs(tc); err == nil {
			t.Errorf("expected dangerous yt-dlp args %q to be rejected", tc)
		}
	}
}
