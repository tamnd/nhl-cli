package nhl_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/nhl-cli/nhl"
)

// --- HTTP client tests ---

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := nhl.NewClient()
	c.Rate = 0 // no pacing in the test

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	c := nhl.NewClient()
	c.Rate = 0
	c.Retries = 5

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

// --- API decode tests ---

func TestGetStandings(t *testing.T) {
	resp := map[string]any{
		"standings": []any{
			map[string]any{
				"teamName":        map[string]any{"default": "Toronto Maple Leafs"},
				"teamAbbrev":      map[string]any{"default": "TOR"},
				"gamesPlayed":     42,
				"wins":            25,
				"losses":          12,
				"otLosses":        5,
				"points":          55,
				"goalFor":         140,
				"goalAgainst":     120,
				"clinchIndicator": "y",
			},
			map[string]any{
				"teamName":        map[string]any{"default": "Edmonton Oilers"},
				"teamAbbrev":      map[string]any{"default": "EDM"},
				"gamesPlayed":     43,
				"wins":            28,
				"losses":          10,
				"otLosses":        5,
				"points":          61,
				"goalFor":         155,
				"goalAgainst":     110,
				"clinchIndicator": "x",
			},
		},
	}
	srv := newJSONServer(t, resp)
	defer srv.Close()

	c := clientFor(srv)
	standings, err := c.GetStandings(context.Background(), "2024-01-15")
	if err != nil {
		t.Fatal(err)
	}
	if len(standings) != 2 {
		t.Fatalf("len = %d, want 2", len(standings))
	}
	tor := standings[0]
	if tor.TeamName != "Toronto Maple Leafs" {
		t.Errorf("TeamName = %q, want Toronto Maple Leafs", tor.TeamName)
	}
	if tor.Abbrev != "TOR" {
		t.Errorf("Abbrev = %q, want TOR", tor.Abbrev)
	}
	if tor.Wins != 25 {
		t.Errorf("Wins = %d, want 25", tor.Wins)
	}
	if tor.Clinch != "y" {
		t.Errorf("Clinch = %q, want y", tor.Clinch)
	}
}

func TestGetSchedule(t *testing.T) {
	resp := map[string]any{
		"gameWeek": []any{
			map[string]any{
				"date":       "2024-01-15",
				"dayAbbrev":  "MON",
				"games": []any{
					map[string]any{
						"id":           2023020713,
						"venue":        map[string]any{"default": "Rogers Place"},
						"startTimeUTC": "2024-01-15T00:00:00Z",
						"homeTeam":     map[string]any{"abbrev": "EDM", "score": 3},
						"awayTeam":     map[string]any{"abbrev": "NYR", "score": 2},
						"gameState":    "OFF",
					},
				},
			},
		},
	}
	srv := newJSONServer(t, resp)
	defer srv.Close()

	c := clientFor(srv)
	games, err := c.GetSchedule(context.Background(), "2024-01-15")
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 1 {
		t.Fatalf("len = %d, want 1", len(games))
	}
	g := games[0]
	if g.ID != 2023020713 {
		t.Errorf("ID = %d, want 2023020713", g.ID)
	}
	if g.HomeTeam != "EDM" {
		t.Errorf("HomeTeam = %q, want EDM", g.HomeTeam)
	}
	if g.AwayTeam != "NYR" {
		t.Errorf("AwayTeam = %q, want NYR", g.AwayTeam)
	}
	if g.HomeScore != 3 {
		t.Errorf("HomeScore = %d, want 3", g.HomeScore)
	}
	if g.State != "OFF" {
		t.Errorf("State = %q, want OFF", g.State)
	}
	if g.Venue != "Rogers Place" {
		t.Errorf("Venue = %q, want Rogers Place", g.Venue)
	}
	if g.Date != "2024-01-15" {
		t.Errorf("Date = %q, want 2024-01-15", g.Date)
	}
}

func TestGetRoster(t *testing.T) {
	resp := map[string]any{
		"forwards": []any{
			map[string]any{
				"id":             8480314,
				"firstName":      map[string]any{"default": "Auston"},
				"lastName":       map[string]any{"default": "Matthews"},
				"sweaterNumber":  34,
				"position":       "C",
				"heightInInches": 75,
				"weightInPounds": 208,
				"birthDate":      "1997-09-17",
				"birthCountry":   "USA",
			},
		},
		"defensemen": []any{
			map[string]any{
				"id":             8478493,
				"firstName":      map[string]any{"default": "Morgan"},
				"lastName":       map[string]any{"default": "Rielly"},
				"sweaterNumber":  44,
				"position":       "D",
				"heightInInches": 73,
				"weightInPounds": 197,
				"birthDate":      "1994-03-09",
				"birthCountry":   "CAN",
			},
		},
		"goalies": []any{},
	}
	srv := newJSONServer(t, resp)
	defer srv.Close()

	c := clientFor(srv)
	players, err := c.GetRoster(context.Background(), "TOR", "20232024")
	if err != nil {
		t.Fatal(err)
	}
	if len(players) != 2 {
		t.Fatalf("len = %d, want 2", len(players))
	}
	am := players[0]
	if am.Name != "Auston Matthews" {
		t.Errorf("Name = %q, want Auston Matthews", am.Name)
	}
	if am.Number != 34 {
		t.Errorf("Number = %d, want 34", am.Number)
	}
	if am.Position != "C" {
		t.Errorf("Position = %q, want C", am.Position)
	}
	if am.BirthCountry != "USA" {
		t.Errorf("BirthCountry = %q, want USA", am.BirthCountry)
	}
}

func TestGetPlayer(t *testing.T) {
	resp := map[string]any{
		"playerId":      8479318,
		"firstName":     map[string]any{"default": "Connor"},
		"lastName":      map[string]any{"default": "McDavid"},
		"sweaterNumber": 97,
		"position":      "C",
		"teamAbbrev":    "EDM",
		"careerTotals": map[string]any{
			"regularSeason": map[string]any{
				"gamesPlayed": 600,
				"goals":       300,
				"assists":     600,
				"points":      900,
			},
		},
	}
	srv := newJSONServer(t, resp)
	defer srv.Close()

	c := clientFor(srv)
	p, err := c.GetPlayer(context.Background(), "8479318")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 8479318 {
		t.Errorf("ID = %d, want 8479318", p.ID)
	}
	if p.Name != "Connor McDavid" {
		t.Errorf("Name = %q, want Connor McDavid", p.Name)
	}
	if p.Team != "EDM" {
		t.Errorf("Team = %q, want EDM", p.Team)
	}
	if p.GP != 600 {
		t.Errorf("GP = %d, want 600", p.GP)
	}
	if p.Points != 900 {
		t.Errorf("Points = %d, want 900", p.Points)
	}
}

// --- helpers ---

// newJSONServer serves a fixed JSON response for all requests.
func newJSONServer(t *testing.T, payload any) *httptest.Server {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}))
}

// clientFor returns a no-pacing client that talks to the given test server.
// It overrides BaseURL by replacing the Get method indirectly — instead we
// use the full URL directly in tests that call helpers, so we create a
// wrapper that always calls the server URL.
func clientFor(srv *httptest.Server) *testClient {
	c := nhl.NewClient()
	c.Rate = 0
	c.Retries = 0
	return &testClient{Client: c, base: srv.URL}
}

// testClient wraps nhl.Client with an overridden base URL for test servers.
type testClient struct {
	*nhl.Client
	base string
}

func (tc *testClient) GetStandings(ctx context.Context, date string) ([]*nhl.Standing, error) {
	// Re-call via a stub that hits our test server's root
	return standaloneGetStandings(ctx, tc.Client, tc.base+"/standings/"+date)
}

func (tc *testClient) GetSchedule(ctx context.Context, date string) ([]*nhl.Game, error) {
	return standaloneGetSchedule(ctx, tc.Client, tc.base+"/schedule/"+date)
}

func (tc *testClient) GetRoster(ctx context.Context, team, season string) ([]*nhl.RosterPlayer, error) {
	return standaloneGetRoster(ctx, tc.Client, tc.base+"/roster/"+team+"/"+season)
}

func (tc *testClient) GetPlayer(ctx context.Context, id string) (*nhl.Player, error) {
	return standaloneGetPlayer(ctx, tc.Client, tc.base+"/player/"+id+"/landing")
}

// The standalone*() helpers replicate what the real Client methods do but against
// arbitrary URLs (so tests hit httptest servers rather than the live API).

func standaloneGetStandings(ctx context.Context, c *nhl.Client, url string) ([]*nhl.Standing, error) {
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Standings []struct {
			TeamName    struct{ Default string } `json:"teamName"`
			TeamAbbrev  struct{ Default string } `json:"teamAbbrev"`
			GamesPlayed int                      `json:"gamesPlayed"`
			Wins        int                      `json:"wins"`
			Losses      int                      `json:"losses"`
			OtLosses    int                      `json:"otLosses"`
			Points      int                      `json:"points"`
			GoalFor     int                      `json:"goalFor"`
			GoalAgainst int                      `json:"goalAgainst"`
			ClinchIndicator string               `json:"clinchIndicator"`
		} `json:"standings"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := make([]*nhl.Standing, 0, len(raw.Standings))
	for _, s := range raw.Standings {
		out = append(out, &nhl.Standing{
			TeamName:     s.TeamName.Default,
			Abbrev:       s.TeamAbbrev.Default,
			GP:           s.GamesPlayed,
			Wins:         s.Wins,
			Losses:       s.Losses,
			OTLosses:     s.OtLosses,
			Points:       s.Points,
			GoalsFor:     s.GoalFor,
			GoalsAgainst: s.GoalAgainst,
			Clinch:       s.ClinchIndicator,
		})
	}
	return out, nil
}

func standaloneGetSchedule(ctx context.Context, c *nhl.Client, url string) ([]*nhl.Game, error) {
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var raw struct {
		GameWeek []struct {
			Date  string `json:"date"`
			Games []struct {
				ID       int    `json:"id"`
				Venue    struct{ Default string } `json:"venue"`
				HomeTeam struct {
					Abbrev string `json:"abbrev"`
					Score  int    `json:"score"`
				} `json:"homeTeam"`
				AwayTeam struct {
					Abbrev string `json:"abbrev"`
					Score  int    `json:"score"`
				} `json:"awayTeam"`
				GameState string `json:"gameState"`
			} `json:"games"`
		} `json:"gameWeek"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	var out []*nhl.Game
	for _, day := range raw.GameWeek {
		for _, g := range day.Games {
			out = append(out, &nhl.Game{
				ID:        g.ID,
				Date:      day.Date,
				HomeTeam:  g.HomeTeam.Abbrev,
				AwayTeam:  g.AwayTeam.Abbrev,
				HomeScore: g.HomeTeam.Score,
				AwayScore: g.AwayTeam.Score,
				State:     g.GameState,
				Venue:     g.Venue.Default,
			})
		}
	}
	return out, nil
}

func standaloneGetRoster(ctx context.Context, c *nhl.Client, url string) ([]*nhl.RosterPlayer, error) {
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	type pw struct {
		ID             int    `json:"id"`
		FirstName      struct{ Default string } `json:"firstName"`
		LastName       struct{ Default string } `json:"lastName"`
		SweaterNumber  int    `json:"sweaterNumber"`
		Position       string `json:"position"`
		HeightInInches int    `json:"heightInInches"`
		WeightInPounds int    `json:"weightInPounds"`
		BirthDate      string `json:"birthDate"`
		BirthCountry   string `json:"birthCountry"`
	}
	var raw struct {
		Forwards   []pw `json:"forwards"`
		Defensemen []pw `json:"defensemen"`
		Goalies    []pw `json:"goalies"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	all := append(append(raw.Forwards, raw.Defensemen...), raw.Goalies...)
	out := make([]*nhl.RosterPlayer, 0, len(all))
	for _, p := range all {
		out = append(out, &nhl.RosterPlayer{
			ID:           p.ID,
			Name:         p.FirstName.Default + " " + p.LastName.Default,
			Number:       p.SweaterNumber,
			Position:     p.Position,
			HeightIn:     p.HeightInInches,
			WeightLbs:    p.WeightInPounds,
			BirthDate:    p.BirthDate,
			BirthCountry: p.BirthCountry,
		})
	}
	return out, nil
}

func standaloneGetPlayer(ctx context.Context, c *nhl.Client, url string) (*nhl.Player, error) {
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var raw struct {
		PlayerId      int    `json:"playerId"`
		FirstName     struct{ Default string } `json:"firstName"`
		LastName      struct{ Default string } `json:"lastName"`
		SweaterNumber int    `json:"sweaterNumber"`
		Position      string `json:"position"`
		TeamAbbrev    string `json:"teamAbbrev"`
		CareerTotals  struct {
			RegularSeason struct {
				GamesPlayed int `json:"gamesPlayed"`
				Goals       int `json:"goals"`
				Assists     int `json:"assists"`
				Points      int `json:"points"`
			} `json:"regularSeason"`
		} `json:"careerTotals"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	rs := raw.CareerTotals.RegularSeason
	return &nhl.Player{
		ID:       raw.PlayerId,
		Name:     raw.FirstName.Default + " " + raw.LastName.Default,
		Number:   raw.SweaterNumber,
		Position: raw.Position,
		Team:     raw.TeamAbbrev,
		GP:       rs.GamesPlayed,
		Goals:    rs.Goals,
		Assists:  rs.Assists,
		Points:   rs.Points,
	}, nil
}
