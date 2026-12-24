package tickettoride

import "time"

const (
	GameType            = "tickettoride"
	EngineVersion       = "tickettoride-v1"
	ReplaySchemaVersion = 1
	StatusMatch         = "match"
	StatusWaiting       = "waiting"
	StatusInitial       = "initial_tickets"
	StatusTurn          = "turn"
	StatusDraw          = "draw"
	StatusTickets       = "tickets"
	StatusEnd           = "end"
)

var Colors = []string{"red", "orange", "yellow", "green", "blue", "purple", "black", "white", "wild"}
var routePoints = []int{0, 1, 2, 4, 7, 10, 15}

type City struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	En   string `json:"en"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
}
type Route struct {
	ID     string `json:"id"`
	A      string `json:"a"`
	B      string `json:"b"`
	Len    int    `json:"len"`
	Color  string `json:"color"`
	Pair   string `json:"pair,omitempty"`
	Bend   int    `json:"bend"`
	Offset int    `json:"offset"`
}
type Ticket struct {
	ID     string `json:"id"`
	A      string `json:"a"`
	B      string `json:"b"`
	Points int    `json:"points"`
}
type Hand [9]int
type Player struct {
	UserID      string   `json:"userID"`
	PlayerID    string   `json:"playerID"`
	DisplayName string   `json:"displayName"`
	SeatIndex   int      `json:"seatIndex"`
	Ready       bool     `json:"ready"`
	GameReady   bool     `json:"gameReady"`
	Online      bool     `json:"online"`
	AI          bool     `json:"ai"`
	Hand        Hand     `json:"hand"`
	Tickets     []string `json:"tickets"`
	Trains      int      `json:"trains"`
	Score       int      `json:"score"`
}
type Action struct {
	ID         int    `json:"id"`
	TurnNumber int    `json:"turnNumber"`
	PlayerID   string `json:"playerID"`
	Kind       string `json:"kind"`
	RouteID    string `json:"routeID"`
	Message    string `json:"message"`
}
type Score struct {
	Routes         int `json:"routes"`
	Completed      int `json:"completed"`
	Failed         int `json:"failed"`
	CompletedCount int `json:"completedCount"`
	Longest        int `json:"longest"`
	Bonus          int `json:"bonus"`
	Total          int `json:"total"`
}
type TicketResult struct {
	Ticket
	Complete bool `json:"complete"`
}
type Result struct {
	WinnerIDs []string                  `json:"winnerIDs"`
	Scores    map[string]int            `json:"scores"`
	Ranks     map[string]int            `json:"ranks"`
	Breakdown map[string]Score          `json:"breakdown"`
	Tickets   map[string][]TicketResult `json:"tickets"`
	Reason    string                    `json:"reason"`
}
type State struct {
	RoomID         string              `json:"roomID"`
	OwnerID        string              `json:"ownerID"`
	Status         string              `json:"status"`
	MaxPlayers     int                 `json:"maxPlayers"`
	Visibility     string              `json:"visibility"`
	MatchRoundNo   int                 `json:"matchRoundNo"`
	RandomSeed     uint64              `json:"randomSeed"`
	RandomCounter  uint64              `json:"randomCounter"`
	Roster         map[string]*Player  `json:"roster"`
	PlayerOrder    []string            `json:"playerOrder"`
	CurrentPlayer  string              `json:"currentPlayer"`
	TurnNumber     int                 `json:"turnNumber"`
	PhaseVersion   int                 `json:"phaseVersion"`
	Claims         map[string]string   `json:"claims"`
	Deck           []int               `json:"deck"`
	Discard        []int               `json:"discard"`
	Market         []int               `json:"market"`
	TicketDeck     []string            `json:"ticketDeck"`
	InitialOffers  map[string][]string `json:"initialOffers"`
	PendingTickets []string            `json:"pendingTickets"`
	SetupIndex     int                 `json:"setupIndex"`
	Draws          int                 `json:"draws"`
	FinalRemaining int                 `json:"finalRemaining"`
	FinalPlayer    string              `json:"finalPlayer"`
	Passes         int                 `json:"passes"`
	Log            []Action            `json:"log"`
	Result         *Result             `json:"result,omitempty"`
	GameStartTime  time.Time           `json:"gameStartTime"`
	TurnDeadline   time.Time           `json:"turnDeadline"`
	NoHumanChecks  int                 `json:"noHumanChecks"`
}
type actionPayload struct {
	TurnNumber   *int     `json:"turnNumber"`
	PhaseVersion *int     `json:"phaseVersion"`
	Index        *int     `json:"index,omitempty"`
	Color        string   `json:"color,omitempty"`
	RouteID      string   `json:"routeID,omitempty"`
	Wild         *int     `json:"wild,omitempty"`
	TicketIDs    []string `json:"ticketIDs,omitempty"`
}
