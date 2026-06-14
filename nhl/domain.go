package nhl

import (
	"context"
	"regexp"
	"strings"
	"unicode"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes the NHL API as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/nhl-cli/nhl"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// nhl:// URIs by routing to the operations Register installs. The same
// Domain also builds the standalone nhl binary (see cli.NewApp), so the
// binary and a host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the NHL driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "nhl",
		Hosts:  []string{"www.nhl.com", "nhl.com"},
		Identity: kit.Identity{
			Binary: "nhl",
			Short:  "A command line for NHL data.",
			Long: `A command line for NHL data.

nhl reads public NHL data over plain HTTPS via api-web.nhle.com/v1, shapes it
into clean records, and prints output that pipes into the rest of your tools.
No API key, nothing to run alongside it.`,
			Site: "nhl.com",
			Repo: "https://github.com/tamnd/nhl-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{Name: "standings", Group: "read", List: true,
		Summary: "Fetch NHL standings for a date",
		Args:    []kit.Arg{{Name: "date", Help: "date YYYY-MM-DD (default today)"}}}, getStandings)

	kit.Handle(app, kit.OpMeta{Name: "schedule", Group: "read", List: true,
		Summary: "Fetch NHL schedule for a date",
		Args:    []kit.Arg{{Name: "date", Help: "date YYYY-MM-DD"}}}, getSchedule)

	kit.Handle(app, kit.OpMeta{Name: "roster", Group: "read", List: true,
		Summary: "Fetch a team's roster",
		Args:    []kit.Arg{{Name: "team", Help: "team abbreviation e.g. TOR, EDM"}}}, getRoster)

	kit.Handle(app, kit.OpMeta{Name: "player", Group: "read", Single: true,
		Summary: "Fetch a player by ID", URIType: "player", Resolver: true,
		Args: []kit.Arg{{Name: "id", Help: "player ID"}}}, getPlayer)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type standingsInput struct {
	Date   string  `kit:"arg" help:"date YYYY-MM-DD (default today)" default:"2024-01-15"`
	Client *Client `kit:"inject"`
}

type scheduleInput struct {
	Date   string  `kit:"arg" help:"date YYYY-MM-DD"`
	Client *Client `kit:"inject"`
}

type rosterInput struct {
	Team   string  `kit:"arg" help:"team abbreviation e.g. TOR, EDM"`
	Season string  `kit:"flag" help:"season e.g. 20232024" default:"20232024"`
	Client *Client `kit:"inject"`
}

type playerInput struct {
	ID     string  `kit:"arg" help:"player ID"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func getStandings(ctx context.Context, in standingsInput, emit func(*Standing) error) error {
	date := in.Date
	if date == "" {
		date = "2024-01-15"
	}
	standings, err := in.Client.GetStandings(ctx, date)
	if err != nil {
		return mapErr(err)
	}
	for _, s := range standings {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

func getSchedule(ctx context.Context, in scheduleInput, emit func(*Game) error) error {
	games, err := in.Client.GetSchedule(ctx, in.Date)
	if err != nil {
		return mapErr(err)
	}
	for _, g := range games {
		if err := emit(g); err != nil {
			return err
		}
	}
	return nil
}

func getRoster(ctx context.Context, in rosterInput, emit func(*RosterPlayer) error) error {
	season := in.Season
	if season == "" {
		season = "20232024"
	}
	players, err := in.Client.GetRoster(ctx, strings.ToUpper(in.Team), season)
	if err != nil {
		return mapErr(err)
	}
	for _, p := range players {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}

func getPlayer(ctx context.Context, in playerInput, emit func(*Player) error) error {
	p, err := in.Client.GetPlayer(ctx, in.ID)
	if err != nil {
		return mapErr(err)
	}
	return emit(p)
}

// --- Resolver: the URI-native string functions, pure and network-free ---

var (
	teamRE = regexp.MustCompile(`^[A-Z]{2,4}$`)
	dateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// Classify turns any accepted input into the canonical (type, id).
//   - 3-letter uppercase team code → ("team", code)
//   - numeric string → ("player", id)
//   - date-like YYYY-MM-DD → ("date", date)
//   - otherwise → ("player", input)
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("empty NHL reference")
	}
	switch {
	case teamRE.MatchString(input):
		return "team", input, nil
	case dateRE.MatchString(input):
		return "date", input, nil
	case isNumeric(input):
		return "player", input, nil
	default:
		return "player", input, nil
	}
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "team":
		return "https://www.nhl.com/" + strings.ToLower(id), nil
	case "player":
		return "https://www.nhl.com/player/" + id, nil
	case "date":
		return "https://www.nhl.com/schedule/" + id, nil
	default:
		return "", errs.Usage("nhl has no resource type %q", uriType)
	}
}

// --- helpers ---

// isNumeric returns true if every rune in s is a digit.
func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// mapErr converts a library error into the kit error kind that carries the right
// exit code.
func mapErr(err error) error {
	return err
}
