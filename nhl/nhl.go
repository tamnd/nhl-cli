// Package nhl is the library behind the nhl command line:
// the HTTP client, request shaping, and the typed data models for the NHL API.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public API throws under load.
// Build your endpoint calls and JSON decoding on top of it.
package nhl

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultUserAgent identifies the client to the NHL API. A real, honest
// User-Agent is both polite and the thing most likely to keep you unblocked.
const DefaultUserAgent = "nhl-cli/dev (+https://github.com/tamnd/nhl-cli)"

// Host is the site this client talks to, and the host the URI driver in
// domain.go claims.
const Host = "api-web.nhle.com"

// BaseURL is the root every request is built from.
const BaseURL = "https://api-web.nhle.com/v1"

// Config holds per-client tunables.
type Config struct {
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults: a 30s timeout, a 200ms minimum gap
// between requests, and five retries on transient errors.
func DefaultConfig() Config {
	return Config{
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   5,
		Timeout:   30 * time.Second,
	}
}

// Client talks to the NHL API over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults.
func NewClient() *Client {
	cfg := DefaultConfig()
	return &Client{
		HTTP:      &http.Client{Timeout: cfg.Timeout},
		UserAgent: cfg.UserAgent,
		Rate:      cfg.Rate,
		Retries:   cfg.Retries,
	}
}

// Get fetches url and returns the response body. It paces and retries according
// to the client's settings. The caller owns nothing extra; the body is read
// fully and closed here.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// --- output types ---

// Standing is one team's row in the NHL standings.
type Standing struct {
	TeamName     string `kit:"id" json:"team_name"`
	Abbrev       string `json:"abbrev"`
	GP           int    `json:"games_played"`
	Wins         int    `json:"wins"`
	Losses       int    `json:"losses"`
	OTLosses     int    `json:"ot_losses"`
	Points       int    `json:"points"`
	GoalsFor     int    `json:"goals_for"`
	GoalsAgainst int    `json:"goals_against"`
	Clinch       string `json:"clinch"` // clinchIndicator e.g. "x", "y", or ""
}

// Game is a single scheduled game or score result.
type Game struct {
	ID        int    `kit:"id" json:"id"`
	Date      string `json:"date"`
	HomeTeam  string `json:"home_team"`
	AwayTeam  string `json:"away_team"`
	HomeScore int    `json:"home_score"`
	AwayScore int    `json:"away_score"`
	State     string `json:"state"`
	Venue     string `json:"venue"`
}

// RosterPlayer is a single player in a team's roster.
type RosterPlayer struct {
	ID           int    `kit:"id" json:"id"`
	Name         string `json:"name"` // firstName.default + " " + lastName.default
	Number       int    `json:"number"`
	Position     string `json:"position"`
	HeightIn     int    `json:"height_in"`
	WeightLbs    int    `json:"weight_lbs"`
	BirthDate    string `json:"birth_date"`
	BirthCountry string `json:"birth_country"`
}

// Player is a single player's full profile with career stats.
type Player struct {
	ID       int    `kit:"id" json:"id"`
	Name     string `json:"name"`
	Number   int    `json:"number"`
	Position string `json:"position"`
	Team     string `json:"team"`
	GP       int    `json:"games_played"`
	Goals    int    `json:"goals"`
	Assists  int    `json:"assists"`
	Points   int    `json:"points"`
}

// --- wire types ---

type localizedStr struct {
	Default string `json:"default"`
}

type standingsResp struct {
	Standings []struct {
		TeamName       localizedStr `json:"teamName"`
		TeamAbbrev     localizedStr `json:"teamAbbrev"`
		GamesPlayed    int          `json:"gamesPlayed"`
		Wins           int          `json:"wins"`
		Losses         int          `json:"losses"`
		OtLosses       int          `json:"otLosses"`
		Points         int          `json:"points"`
		GoalFor        int          `json:"goalFor"`
		GoalAgainst    int          `json:"goalAgainst"`
		ClinchIndicator string      `json:"clinchIndicator"`
	} `json:"standings"`
}

type scheduleResp struct {
	GameWeek []struct {
		Date  string `json:"date"`
		Games []struct {
			ID           int          `json:"id"`
			Venue        localizedStr `json:"venue"`
			StartTimeUTC string       `json:"startTimeUTC"`
			HomeTeam     struct {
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

type rosterResp struct {
	Forwards   []rosterPlayerWire `json:"forwards"`
	Defensemen []rosterPlayerWire `json:"defensemen"`
	Goalies    []rosterPlayerWire `json:"goalies"`
}

type rosterPlayerWire struct {
	ID            int          `json:"id"`
	FirstName     localizedStr `json:"firstName"`
	LastName      localizedStr `json:"lastName"`
	SweaterNumber int          `json:"sweaterNumber"`
	Position      string       `json:"position"`
	HeightInInches int         `json:"heightInInches"`
	WeightInPounds int         `json:"weightInPounds"`
	BirthDate     string       `json:"birthDate"`
	BirthCountry  string       `json:"birthCountry"`
}

type playerResp struct {
	PlayerId      int          `json:"playerId"`
	FirstName     localizedStr `json:"firstName"`
	LastName      localizedStr `json:"lastName"`
	SweaterNumber int          `json:"sweaterNumber"`
	Position      string       `json:"position"`
	TeamAbbrev    string       `json:"teamAbbrev"`
	CareerTotals  struct {
		RegularSeason struct {
			GamesPlayed int `json:"gamesPlayed"`
			Goals       int `json:"goals"`
			Assists     int `json:"assists"`
			Points      int `json:"points"`
		} `json:"regularSeason"`
	} `json:"careerTotals"`
}

// --- API methods ---

// GetStandings fetches the NHL standings for the given date (YYYY-MM-DD).
func (c *Client) GetStandings(ctx context.Context, date string) ([]*Standing, error) {
	url := BaseURL + "/standings/" + date
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp standingsResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse standings: %w", err)
	}
	out := make([]*Standing, 0, len(resp.Standings))
	for _, s := range resp.Standings {
		out = append(out, &Standing{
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

// GetSchedule fetches the NHL schedule for the week containing the given date.
func (c *Client) GetSchedule(ctx context.Context, date string) ([]*Game, error) {
	url := BaseURL + "/schedule/" + date
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp scheduleResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse schedule: %w", err)
	}
	var out []*Game
	for _, day := range resp.GameWeek {
		for _, g := range day.Games {
			out = append(out, &Game{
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

// GetRoster fetches the NHL roster for the given team and season.
func (c *Client) GetRoster(ctx context.Context, team, season string) ([]*RosterPlayer, error) {
	url := BaseURL + "/roster/" + team + "/" + season
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp rosterResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse roster: %w", err)
	}
	all := append(append(resp.Forwards, resp.Defensemen...), resp.Goalies...)
	out := make([]*RosterPlayer, 0, len(all))
	for _, p := range all {
		out = append(out, &RosterPlayer{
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

// GetPlayer fetches the player landing page by player ID.
func (c *Client) GetPlayer(ctx context.Context, id string) (*Player, error) {
	url := BaseURL + "/player/" + id + "/landing"
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp playerResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse player: %w", err)
	}
	rs := resp.CareerTotals.RegularSeason
	return &Player{
		ID:       resp.PlayerId,
		Name:     resp.FirstName.Default + " " + resp.LastName.Default,
		Number:   resp.SweaterNumber,
		Position: resp.Position,
		Team:     resp.TeamAbbrev,
		GP:       rs.GamesPlayed,
		Goals:    rs.Goals,
		Assists:  rs.Assists,
		Points:   rs.Points,
	}, nil
}
