package carcassonne

import (
	"encoding/json"
	"time"
)

const (
	StatusMatch   = "match"
	StatusWaiting = "waiting"
	StatusPlace   = "place_tile"
	StatusClaim   = "place_meeple"
	StatusScore   = "turn_result"
	StatusEnd     = "end"
)

type Tile struct {
	X    int    `json:"x"`
	Y    int    `json:"y"`
	Type string `json:"type"`
	Rot  int    `json:"rot"`
}
type Claim struct {
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Feature string `json:"feature"`
	Owner   string `json:"owner"`
}
type Player struct {
	UserID      string         `json:"userID,omitempty"`
	PlayerID    string         `json:"playerID"`
	DisplayName string         `json:"displayName,omitempty"`
	Online      bool           `json:"online"`
	Ready       bool           `json:"ready"`
	GameReady   bool           `json:"gameReady"`
	AI          bool           `json:"ai"`
	SeatIndex   int            `json:"seatIndex"`
	Score       int            `json:"score"`
	Supply      int            `json:"supply"`
	Breakdown   map[string]int `json:"breakdown"`
}
type Move struct {
	X          int `json:"x"`
	Y          int `json:"y"`
	Rot        int `json:"rot"`
	TurnNumber int `json:"turnNumber"`
}
type ClaimMove struct {
	Feature    string `json:"feature"`
	TurnNumber int    `json:"turnNumber"`
}
type Feature struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Ports    []int  `json:"ports"`
	Adjacent []int  `json:"adjacent"`
}
type Part struct {
	Tile    Tile    `json:"tile"`
	Feature Feature `json:"feature"`
	Key     string  `json:"key"`
}
type Region struct {
	Parts    []Part `json:"parts"`
	Tiles    []Tile `json:"tiles"`
	Open     int    `json:"open"`
	Shields  int    `json:"shields"`
	Complete bool   `json:"complete"`
}
type Option struct {
	Feature   Feature `json:"feature"`
	Available bool    `json:"available"`
	Reason    string  `json:"reason"`
	Region    Region  `json:"region"`
	Cities    int     `json:"cities"`
}
type Award struct {
	Kind     string   `json:"kind"`
	Points   int      `json:"points"`
	Winners  []string `json:"winners"`
	Returned []Claim  `json:"returned"`
	Region   Region   `json:"region"`
	Cities   int      `json:"cities"`
}
type Action struct {
	ID         int    `json:"id"`
	TurnNumber int    `json:"turnNumber"`
	PlayerID   string `json:"playerID"`
	Kind       string `json:"kind"`
	Tile       *Tile  `json:"tile,omitempty"`
	Feature    string `json:"feature"`
	Automatic  bool   `json:"automatic"`
}
type Result struct {
	WinnerIDs []string       `json:"winnerIDs"`
	Scores    map[string]int `json:"scores"`
	Ranks     map[string]int `json:"ranks"`
	Turns     int            `json:"turns"`
	Reason    string         `json:"reason"`
}
type State struct {
	RoomID             string             `json:"roomID"`
	OwnerID            string             `json:"ownerID"`
	Status             string             `json:"status"`
	MaxPlayers         int                `json:"maxPlayers"`
	Visibility         string             `json:"visibility"`
	MatchRoundNo       int                `json:"matchRoundNo"`
	RandomSeed         uint64             `json:"randomSeed"`
	RandomCounter      uint64             `json:"randomCounter"`
	Roster             map[string]*Player `json:"roster"`
	PlayerOrder        []string           `json:"playerOrder"`
	TurnNumber         int                `json:"turnNumber"`
	CurrentPlayer      string             `json:"currentPlayer"`
	Board              []Tile             `json:"board"`
	Claims             []Claim            `json:"claims"`
	Deck               []string           `json:"deck"`
	Discard            []string           `json:"discard"`
	DrawIndex          int                `json:"drawIndex"`
	CurrentTile        string             `json:"currentTile"`
	LastTile           *Tile              `json:"lastTile,omitempty"`
	Awards             []Award            `json:"awards"`
	Log                []Action           `json:"log"`
	Result             *Result            `json:"result,omitempty"`
	GameStartTime      time.Time          `json:"gameStartTime"`
	TurnDeadline       time.Time          `json:"turnDeadline"`
	TransitionDeadline time.Time          `json:"transitionDeadline"`
	NoHumanChecks      int                `json:"noHumanChecks"`
}

func emptyPlayer() Player {
	return Player{Supply: 7, Breakdown: map[string]int{"city": 0, "road": 0, "monastery": 0, "field": 0}}
}
func cloneState(s *State) *State {
	data, _ := json.Marshal(s)
	var out State
	_ = json.Unmarshal(data, &out)
	return &out
}
