package api

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSplitPath(t *testing.T) {
	cases := map[string][]string{
		"":              nil,
		"/":             nil,
		"/2026/trip":    {"2026", "trip"},
		"2026/trip/":    {"2026", "trip"},
		"  /a/ b /c  ":  {"a", "b", "c"},
		"//double//sep": {"double", "sep"},
	}
	for in, want := range cases {
		if got := splitPath(in); !reflect.DeepEqual(got, want) {
			t.Errorf("splitPath(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestBaseName(t *testing.T) {
	cases := map[string]string{
		"/PhotoLibrary/2026": "2026",
		"trip":               "trip",
		"/a/b/c/":            "c",
	}
	for in, want := range cases {
		if got := baseName(in); got != want {
			t.Errorf("baseName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAPIName(t *testing.T) {
	c := &Client{Space: Personal}
	if got := c.api("Browse.Album"); got != "SYNO.Foto.Browse.Album" {
		t.Errorf("personal: got %q", got)
	}
	c.Space = Shared
	if got := c.api("Browse.Album"); got != "SYNO.FotoTeam.Browse.Album" {
		t.Errorf("shared: got %q", got)
	}
}

func TestQuoteAndIntArray(t *testing.T) {
	if got := quoteJSON(`My "Album"`); got != `"My \"Album\""` {
		t.Errorf("quoteJSON = %s", got)
	}
	if got := jsonIntArray([]int{1, 2, 3}); got != "[1,2,3]" {
		t.Errorf("jsonIntArray = %s", got)
	}
}

func TestEnvelopeDecodeAndError(t *testing.T) {
	// Success envelope decodes data into out.
	c := &Client{}
	_ = c
	var env envelope
	if err := json.Unmarshal([]byte(`{"success":true,"data":{"x":5}}`), &env); err != nil {
		t.Fatal(err)
	}
	if !env.Success {
		t.Fatal("expected success")
	}

	// Auth error classification.
	if !IsAuthError(&APIError{Code: 105}) {
		t.Error("105 should be an auth error")
	}
	if IsAuthError(&APIError{Code: 400}) {
		t.Error("400 should not be an auth error")
	}
	if got := (&APIError{API: "SYNO.Foto.X", Method: "list", Code: 105}).Error(); got == "" {
		t.Error("empty error string")
	}
}
