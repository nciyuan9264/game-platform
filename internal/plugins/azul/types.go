package azul

import (
	"encoding/json"
	"time"
)

const (
	StatusMatch       = "match"
	StatusWaiting     = "waiting"
	StatusDraft       = "drafting"
	StatusRoundResult = "round_result"
	StatusEnd         = "end"
)

type PatternLine struct {
	Color int `json:"color"`
	Count int `json:"count"`
}
type Board struct {
	Score int            `json:"score"`
	Lines [5]PatternLine `json:"lines"`
	Wall  [5][5]bool     `json:"wall"`
	Floor []int          `json:"floor"`
}
type Player struct {
	UserID      string `json:"userID,omitempty"`
	PlayerID    string `json:"playerID"`
	DisplayName string `json:"displayName,omitempty"`
	Online      bool   `json:"online"`
	Ready       bool   `json:"ready"`
	GameReady   bool   `json:"gameReady"`
	AI          bool   `json:"ai"`
	SeatIndex   int    `json:"seatIndex"`
	Board       Board  `json:"board"`
}
type TakeTiles struct {
	Source int `json:"source"`
	Color  int `json:"color"`
	Row    int `json:"row"`
}
type MoveOption struct {
	TakeTiles
	Count      int  `json:"count"`
	Placed     int  `json:"placed"`
	Overflow   int  `json:"overflow"`
	First      bool `json:"first"`
	Penalty    int  `json:"penalty"`
	Points     int  `json:"points"`
	Complete   bool `json:"complete"`
	Horizontal int  `json:"horizontal"`
	Vertical   int  `json:"vertical"`
}
type WallMove struct {
	Row        int `json:"row"`
	Col        int `json:"col"`
	Color      int `json:"color"`
	Points     int `json:"points"`
	Horizontal int `json:"horizontal"`
	Vertical   int `json:"vertical"`
}
type Bonus struct {
	Rows    int `json:"rows"`
	Columns int `json:"columns"`
	Colors  int `json:"colors"`
	Total   int `json:"total"`
}
type RoundResult struct {
	Before  int        `json:"before"`
	Gain    int        `json:"gain"`
	Penalty int        `json:"penalty"`
	After   int        `json:"after"`
	Moves   []WallMove `json:"moves"`
	Bonus   Bonus      `json:"bonus"`
}
type Action struct {
	ID       int    `json:"id"`
	Round    int    `json:"round"`
	PlayerID string `json:"playerID"`
	Kind     string `json:"kind"`
	TakeTiles
	Count     int  `json:"count"`
	Placed    int  `json:"placed"`
	Overflow  int  `json:"overflow"`
	First     bool `json:"first"`
	Automatic bool `json:"automatic"`
}
type Result struct {
	WinnerIDs []string       `json:"winnerIDs"`
	Scores    map[string]int `json:"scores"`
	Ranks     map[string]int `json:"ranks"`
	Rounds    int            `json:"rounds"`
	Reason    string         `json:"reason"`
}
type State struct {
	RoomID             string                 `json:"roomID"`
	OwnerID            string                 `json:"ownerID"`
	Status             string                 `json:"status"`
	MaxPlayers         int                    `json:"maxPlayers"`
	Visibility         string                 `json:"visibility"`
	MatchRoundNo       int                    `json:"matchRoundNo"`
	RandomSeed         uint64                 `json:"randomSeed"`
	RandomCounter      uint64                 `json:"randomCounter"`
	Roster             map[string]*Player     `json:"roster"`
	PlayerOrder        []string               `json:"playerOrder"`
	Round              int                    `json:"round"`
	TurnNumber         int                    `json:"turnNumber"`
	CurrentPlayer      string                 `json:"currentPlayer"`
	NextStarter        string                 `json:"nextStarter"`
	Factories          [][]int                `json:"factories"`
	Center             []int                  `json:"center"`
	FirstAvailable     bool                   `json:"firstAvailable"`
	Bag                []int                  `json:"bag"`
	Discard            []int                  `json:"discard"`
	RoundResults       map[string]RoundResult `json:"roundResults"`
	NextRoundReady     map[string]bool        `json:"nextRoundReady,omitempty"`
	Log                []Action               `json:"log"`
	Result             *Result                `json:"result,omitempty"`
	GameStartTime      time.Time              `json:"gameStartTime"`
	TurnDeadline       time.Time              `json:"turnDeadline"`
	TransitionDeadline time.Time              `json:"transitionDeadline"`
	NoHumanChecks      int                    `json:"noHumanChecks"`
}

func emptyBoard() Board {
	b := Board{Floor: []int{}}
	for i := range b.Lines {
		b.Lines[i].Color = -1
	}
	return b
}
func cloneState(s *State) *State {
	data, _ := json.Marshal(s)
	var out State
	_ = json.Unmarshal(data, &out)
	return &out
}
