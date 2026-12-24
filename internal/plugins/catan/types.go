package catan

import (
	"encoding/json"
	"time"
)

const (
	StatusMatch      = "match"
	StatusWaiting    = "waiting"
	StatusSettlement = "setup_settlement"
	StatusRoad       = "setup_road"
	StatusRoll       = "roll"
	StatusAction     = "action"
	StatusDiscard    = "discard"
	StatusRobber     = "robber"
	StatusSteal      = "steal"
	StatusFreeRoads  = "free_roads"
	StatusEnd        = "end"
	Wood             = 0
	Brick            = 1
	Wool             = 2
	Grain            = 3
	Ore              = 4
	Knight           = 0
	RoadBuilding     = 1
	Plenty           = 2
	Monopoly         = 3
	VictoryPoint     = 4
)

type Resources [5]int

func (r Resources) Total() int {
	n := 0
	for _, v := range r {
		n += v
	}
	return n
}
func (r Resources) Has(cost Resources) bool {
	for i, v := range cost {
		if v < 0 || r[i] < v {
			return false
		}
	}
	return true
}

var costs = map[string]Resources{"road": {1, 1, 0, 0, 0}, "settlement": {1, 1, 1, 1, 0}, "city": {0, 0, 0, 2, 3}, "development": {0, 0, 1, 1, 1}}

type Tile struct {
	ID       int   `json:"id"`
	Q        int   `json:"q"`
	R        int   `json:"r"`
	Resource int   `json:"resource"`
	Number   int   `json:"number"`
	Vertices []int `json:"vertices"`
}
type Vertex struct {
	ID    int    `json:"id"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Hexes []int  `json:"hexes"`
	Edges []int  `json:"edges"`
	Owner string `json:"owner"`
	Level int    `json:"level"`
}
type Edge struct {
	ID    int    `json:"id"`
	A     int    `json:"a"`
	B     int    `json:"b"`
	Owner string `json:"owner"`
}
type Port struct {
	A        int `json:"a"`
	B        int `json:"b"`
	Resource int `json:"resource"`
	Ratio    int `json:"ratio"`
}
type Board struct {
	Tiles    []Tile   `json:"tiles"`
	Vertices []Vertex `json:"vertices"`
	Edges    []Edge   `json:"edges"`
	Ports    []Port   `json:"ports"`
}
type Player struct {
	UserID          string    `json:"userID,omitempty"`
	PlayerID        string    `json:"playerID"`
	DisplayName     string    `json:"displayName,omitempty"`
	Online          bool      `json:"online"`
	Ready           bool      `json:"ready"`
	GameReady       bool      `json:"gameReady"`
	AI              bool      `json:"ai"`
	SeatIndex       int       `json:"seatIndex"`
	Resources       Resources `json:"resources"`
	Development     Resources `json:"development"`
	NewDevelopment  Resources `json:"newDevelopment"`
	Knights         int       `json:"knights"`
	UsedDevelopment bool      `json:"usedDevelopment"`
}
type Offer struct {
	ID        int             `json:"id"`
	PlayerID  string          `json:"playerID"`
	Give      Resources       `json:"give"`
	Want      Resources       `json:"want"`
	Responses map[string]bool `json:"responses"`
}
type Action struct {
	ID         int    `json:"id"`
	TurnNumber int    `json:"turnNumber"`
	PlayerID   string `json:"playerID"`
	Kind       string `json:"kind"`
	Target     int    `json:"target"`
	Message    string `json:"message"`
}
type Score struct {
	Buildings     int `json:"buildings"`
	LongestRoad   int `json:"longestRoad"`
	LargestArmy   int `json:"largestArmy"`
	VictoryPoints int `json:"victoryPoints"`
	Total         int `json:"total"`
}
type Result struct {
	WinnerIDs []string         `json:"winnerIDs"`
	Scores    map[string]int   `json:"scores"`
	Ranks     map[string]int   `json:"ranks"`
	Breakdown map[string]Score `json:"breakdown"`
	Rounds    int              `json:"rounds"`
	Reason    string           `json:"reason"`
}
type BuildOption struct {
	Kind   string    `json:"kind"`
	Target int       `json:"target"`
	Cost   Resources `json:"cost"`
}
type State struct {
	RoomID           string             `json:"roomID"`
	OwnerID          string             `json:"ownerID"`
	Status           string             `json:"status"`
	MaxPlayers       int                `json:"maxPlayers"`
	Visibility       string             `json:"visibility"`
	MatchRoundNo     int                `json:"matchRoundNo"`
	RandomSeed       uint64             `json:"randomSeed"`
	RandomCounter    uint64             `json:"randomCounter"`
	Roster           map[string]*Player `json:"roster"`
	PlayerOrder      []string           `json:"playerOrder"`
	Board            Board              `json:"board"`
	Bank             Resources          `json:"bank"`
	Deck             []int              `json:"deck"`
	PlayedCards      Resources          `json:"playedCards"`
	CurrentPlayer    string             `json:"currentPlayer"`
	Round            int                `json:"round"`
	TurnNumber       int                `json:"turnNumber"`
	PhaseVersion     int                `json:"phaseVersion"`
	SetupOrder       []string           `json:"setupOrder"`
	SetupIndex       int                `json:"setupIndex"`
	SetupVertex      int                `json:"setupVertex"`
	Dice             [2]int             `json:"dice"`
	Robber           int                `json:"robber"`
	Discards         map[string]int     `json:"discards"`
	FreeRoads        int                `json:"freeRoads"`
	ResumePhase      string             `json:"resumePhase"`
	LongestRoadOwner string             `json:"longestRoadOwner"`
	LargestArmyOwner string             `json:"largestArmyOwner"`
	Offer            *Offer             `json:"offer,omitempty"`
	OfferNumber      int                `json:"offerNumber"`
	Log              []Action           `json:"log"`
	Result           *Result            `json:"result,omitempty"`
	GameStartTime    time.Time          `json:"gameStartTime"`
	TurnDeadline     time.Time          `json:"turnDeadline"`
	NoHumanChecks    int                `json:"noHumanChecks"`
	// Only used by the in-memory, redacted AI view. Never part of a snapshot.
	PublicCounts  map[string]int `json:"-"`
	DeckRemaining int            `json:"-"`
}

// The wire action structs use pointers to distinguish a missing field from 0.
type actionPayload struct {
	TurnNumber   *int       `json:"turnNumber"`
	PhaseVersion *int       `json:"phaseVersion"`
	Building     string     `json:"building,omitempty"`
	Target       *int       `json:"target,omitempty"`
	Resources    *Resources `json:"resources,omitempty"`
	Give         *Resources `json:"give,omitempty"`
	Want         *Resources `json:"want,omitempty"`
	OfferID      *int       `json:"offerID,omitempty"`
	PlayerID     string     `json:"playerID,omitempty"`
	Accept       *bool      `json:"accept,omitempty"`
	Card         *int       `json:"card,omitempty"`
}

func cloneState(s *State) *State {
	data, _ := json.Marshal(s)
	var out State
	_ = json.Unmarshal(data, &out)
	return &out
}
func resourceCount(s *State, id string) int {
	if s.PublicCounts != nil {
		return s.PublicCounts[id]
	}
	return s.Roster[id].Resources.Total()
}
