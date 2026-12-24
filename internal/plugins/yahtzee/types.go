package yahtzee

import "time"

const (
	GameType            = "yahtzee"
	EngineVersion       = "yahtzee-v1"
	ReplaySchemaVersion = 1
	turnTimeout         = 120 * time.Second
)

var Categories = []string{"ones", "twos", "threes", "fours", "fives", "sixes", "three-kind", "four-kind", "full-house", "small-straight", "large-straight", "yahtzee", "chance"}

type Player struct {
	UserID       string         `json:"userID,omitempty"`
	PlayerID     string         `json:"playerID"`
	DisplayName  string         `json:"displayName,omitempty"`
	Online       bool           `json:"online"`
	Ready        bool           `json:"ready"`
	GameReady    bool           `json:"gameReady"`
	AI           bool           `json:"ai"`
	SeatIndex    int            `json:"seatIndex"`
	Scores       map[string]int `json:"scores"`
	YahtzeeBonus int            `json:"yahtzeeBonus"`
}
type Score struct {
	Upper        int `json:"upper"`
	UpperBonus   int `json:"upperBonus"`
	Lower        int `json:"lower"`
	YahtzeeBonus int `json:"yahtzeeBonus"`
	Total        int `json:"total"`
	Filled       int `json:"filled"`
}
type Option struct {
	Category     string `json:"category"`
	Score        int    `json:"score"`
	YahtzeeBonus int    `json:"yahtzeeBonus"`
	UpperBonus   int    `json:"upperBonus"`
}
type Action struct {
	ID           int    `json:"id"`
	TurnNumber   int    `json:"turnNumber"`
	PlayerID     string `json:"playerID"`
	Kind         string `json:"kind"`
	Dice         []int  `json:"dice"`
	Held         []bool `json:"held"`
	RollCount    int    `json:"rollCount"`
	Category     string `json:"category,omitempty"`
	Score        int    `json:"score"`
	YahtzeeBonus int    `json:"yahtzeeBonus"`
	UpperBonus   int    `json:"upperBonus"`
	Automatic    bool   `json:"automatic"`
}
type Result struct {
	WinnerIDs []string         `json:"winnerIDs"`
	Ranks     map[string]int   `json:"ranks"`
	Breakdown map[string]Score `json:"breakdown"`
	Reason    string           `json:"reason"`
}
type State struct {
	RoomID        string             `json:"roomID"`
	OwnerID       string             `json:"ownerID"`
	Status        string             `json:"status"`
	Visibility    string             `json:"visibility"`
	MaxPlayers    int                `json:"maxPlayers"`
	MatchRoundNo  int                `json:"matchRoundNo"`
	RandomSeed    uint64             `json:"randomSeed"`
	RandomCounter uint64             `json:"randomCounter"`
	Roster        map[string]*Player `json:"roster"`
	PlayerOrder   []string           `json:"playerOrder"`
	CurrentPlayer string             `json:"currentPlayer"`
	TurnNumber    int                `json:"turnNumber"`
	PhaseVersion  int                `json:"phaseVersion"`
	Dice          [5]int             `json:"dice"`
	Held          [5]bool            `json:"held"`
	RollCount     int                `json:"rollCount"`
	Log           []Action           `json:"log"`
	Result        *Result            `json:"result,omitempty"`
	GameStartTime time.Time          `json:"gameStartTime,omitempty"`
	TurnDeadline  time.Time          `json:"turnDeadline,omitempty"`
	NoHumanChecks int                `json:"noHumanChecks"`
}
type actionPayload struct {
	TurnNumber   *int   `json:"turnNumber"`
	PhaseVersion *int   `json:"phaseVersion"`
	Index        *int   `json:"index,omitempty"`
	Category     string `json:"category,omitempty"`
}
