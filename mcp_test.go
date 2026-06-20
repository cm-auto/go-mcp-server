package mcp

import (
	"encoding/json"
	"testing"
)

// assertJSON marshals got and checks it equals want (semantically, by
// unmarshaling both sides into any and comparing).
func assertJSON(t *testing.T, got any, want string) {
	t.Helper()
	gotBytes, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var gotAny, wantAny any
	if err := json.Unmarshal(gotBytes, &gotAny); err != nil {
		t.Fatalf("unmarshal got: %v", err)
	}
	if err := json.Unmarshal([]byte(want), &wantAny); err != nil {
		t.Fatalf("unmarshal want: %v", err)
	}
	if !jsonEqual(gotAny, wantAny) {
		t.Errorf("JSON mismatch\n got:  %s\n want: %s", gotBytes, want)
	}
}

func jsonEqual(a, b any) bool {
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(ab) == string(bb)
}

func TestTextResult(t *testing.T) {
	assertJSON(t, TextResult("hello"),
		`{"content":[{"type":"text","text":"hello"}]}`)
}

func TestErrorResult(t *testing.T) {
	assertJSON(t, ErrorResult("boom"),
		`{"content":[{"type":"text","text":"boom"}],"isError":true}`)
}

func TestImageResult(t *testing.T) {
	// "PNG" header bytes -> "UE5H" base64
	assertJSON(t, ImageResult([]byte("PNG"), "image/png"),
		`{"content":[{"type":"image","data":"UE5H","mimeType":"image/png"}]}`)
}

func TestAudioResult(t *testing.T) {
	assertJSON(t, AudioResult([]byte("WAV"), "audio/wav"),
		`{"content":[{"type":"audio","data":"V0FW","mimeType":"audio/wav"}]}`)
}

func TestBlobResourceResult(t *testing.T) {
	assertJSON(t, BlobResourceResult("file:///x.bin", "application/octet-stream", []byte("BIN")),
		`{"content":[{"type":"resource","resource":{"uri":"file:///x.bin","mimeType":"application/octet-stream","blob":"QklO"}}]}`)
}

func TestTextResourceResult(t *testing.T) {
	assertJSON(t, TextResourceResult("file:///x.md", "text/markdown", "# hi"),
		`{"content":[{"type":"resource","resource":{"uri":"file:///x.md","mimeType":"text/markdown","text":"# hi"}}]}`)
}

func TestMultipleContentBlocks(t *testing.T) {
	out := Result(
		Content{Type: "text", Text: "see image:"},
		Content{Type: "image", Data: "UE5H", MimeType: "image/png"},
	)
	assertJSON(t, out,
		`{"content":[{"type":"text","text":"see image:"},{"type":"image","data":"UE5H","mimeType":"image/png"}]}`)
}
