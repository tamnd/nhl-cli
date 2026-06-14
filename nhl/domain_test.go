package nhl

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring (mint, body, resolve), which need no network. The client's
// HTTP behaviour and API decoding are covered in nhl_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "nhl" {
		t.Errorf("Scheme = %q, want nhl", info.Scheme)
	}
	if len(info.Hosts) == 0 {
		t.Error("Hosts is empty")
	}
	if info.Identity.Binary != "nhl" {
		t.Errorf("Identity.Binary = %q, want nhl", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in  string
		typ string
		id  string
	}{
		{"TOR", "team", "TOR"},
		{"EDM", "team", "EDM"},
		{"VAN", "team", "VAN"},
		{"8479318", "player", "8479318"},
		{"2024-01-15", "date", "2024-01-15"},
		{"123456", "player", "123456"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		typ  string
		id   string
		want string
	}{
		{"team", "TOR", "https://www.nhl.com/tor"},
		{"player", "8479318", "https://www.nhl.com/player/8479318"},
		{"date", "2024-01-15", "https://www.nhl.com/schedule/2024-01-15"},
	}
	for _, tc := range cases {
		got, err := Domain{}.Locate(tc.typ, tc.id)
		if err != nil || got != tc.want {
			t.Errorf("Locate(%q, %q) = (%q, %v), want (%q, nil)",
				tc.typ, tc.id, got, err, tc.want)
		}
	}
	_, err := Domain{}.Locate("unknown", "x")
	if err == nil {
		t.Error("Locate(unknown) should return error")
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("game", "123")
	if err == nil {
		t.Error("Locate(game) should return error for unknown type")
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify('') should return error")
	}
}

// TestHostWiring mounts the driver in a kit Host (the runtime ant drives) and
// checks the round trip: a record mints to its URI and a bare id resolves
// back to the right type. The init in domain.go registers the domain.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	p := &Player{ID: 8479318, Name: "Connor McDavid", Number: 97, Position: "C", Team: "EDM"}
	u, err := h.Mint(p)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "nhl://player/8479318"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("nhl", "8479318")
	if err != nil || got.String() != "nhl://player/8479318" {
		t.Errorf("ResolveOn = (%q, %v), want nhl://player/8479318", got.String(), err)
	}
}
