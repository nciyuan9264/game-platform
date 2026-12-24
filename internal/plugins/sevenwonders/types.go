package sevenwonders

import (
	"encoding/json"
	"errors"
	"slices"
	"time"
)

const (
	StatusMatch    = "match"
	StatusWaiting  = "waiting"
	StatusDraft    = "draft_wonders"
	StatusPlaying  = "playing"
	StatusProgress = "choose_progress"
	StatusResolve  = "resolve_wonder"
	StatusStarter  = "choose_starter"
	StatusEnd      = "end"
)

// Resource indexes are wood, stone, clay, glass and papyrus.
type Resources [5]int
type Card struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	English    string    `json:"english"`
	Age        int       `json:"age"`
	Kind       string    `json:"kind"`
	Cost       Resources `json:"cost"`
	Coins      int       `json:"coins"`
	Points     int       `json:"points"`
	Shields    int       `json:"shields"`
	Science    string    `json:"science"`
	Production Resources `json:"production"`
	Flex       []int     `json:"flex"`
	Discount   []int     `json:"discount"`
	Gain       int       `json:"gain"`
	GainKind   string    `json:"gainKind"`
	GainRate   int       `json:"gainRate"`
	Link       string    `json:"link"`
	Chain      string    `json:"chain"`
	Guild      string    `json:"guild"`
	Art        int       `json:"art"`
}
type Wonder struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	English string    `json:"english"`
	Cost    Resources `json:"cost"`
	Points  int       `json:"points"`
	Gain    int       `json:"gain"`
	Loss    int       `json:"loss"`
	Shields int       `json:"shields"`
	Again   bool      `json:"again"`
	Flex    []int     `json:"flex"`
	Special string    `json:"special"`
	Art     int       `json:"art"`
}
type Token struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Points      int    `json:"points"`
	Gain        int    `json:"gain"`
}
type Breakdown struct {
	Buildings int `json:"buildings"`
	Blue      int `json:"blue"`
	Wonders   int `json:"wonders"`
	Guilds    int `json:"guilds"`
	Progress  int `json:"progress"`
	Military  int `json:"military"`
	Coins     int `json:"coins"`
	Total     int `json:"total"`
}
type Board struct {
	Coins      int       `json:"coins"`
	Cards      []string  `json:"cards"`
	Wonders    []string  `json:"wonders"`
	Built      []string  `json:"built"`
	Tokens     []string  `json:"tokens"`
	Production Resources `json:"production"`
	Science    []string  `json:"science"`
	Score      int       `json:"score"`
	Breakdown  Breakdown `json:"breakdown"`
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
type Slot struct {
	Index   int    `json:"index"`
	Row     int    `json:"row"`
	X       int    `json:"x"`
	CardID  string `json:"cardID"`
	FaceUp  bool   `json:"faceUp"`
	Removed bool   `json:"removed"`
	Covers  []int  `json:"covers"`
}
type Quote struct {
	Total   int       `json:"total"`
	Fixed   int       `json:"fixed"`
	Trade   int       `json:"trade"`
	Chain   bool      `json:"chain"`
	Missing Resources `json:"missing"`
	Prices  Resources `json:"prices"`
}
type Decision struct {
	TurnNumber int    `json:"turnNumber"`
	CardID     string `json:"cardID,omitempty"`
	WonderID   string `json:"wonderID,omitempty"`
	TokenID    string `json:"tokenID,omitempty"`
	PlayerID   string `json:"playerID,omitempty"`
	Mode       string `json:"mode,omitempty"`
}
type MoveOption struct {
	Decision
	Quote      Quote `json:"quote"`
	Affordable bool  `json:"affordable"`
	Gain       int   `json:"gain"`
}
type Action struct {
	ID       int    `json:"id"`
	Age      int    `json:"age"`
	PlayerID string `json:"playerID"`
	Kind     string `json:"kind"`
	CardID   string `json:"cardID"`
	WonderID string `json:"wonderID"`
	TokenID  string `json:"tokenID"`
	Paid     int    `json:"paid"`
	Gain     int    `json:"gain"`
}
type Result struct {
	WinnerIDs []string       `json:"winnerIDs"`
	Scores    map[string]int `json:"scores"`
	Ranks     map[string]int `json:"ranks"`
	Reason    string         `json:"reason"`
	Age       int            `json:"age"`
}
type State struct {
	RoomID         string             `json:"roomID"`
	OwnerID        string             `json:"ownerID"`
	Status         string             `json:"status"`
	MaxPlayers     int                `json:"maxPlayers"`
	Visibility     string             `json:"visibility"`
	MatchRoundNo   int                `json:"matchRoundNo"`
	RandomSeed     uint64             `json:"randomSeed"`
	RandomCounter  uint64             `json:"randomCounter"`
	Roster         map[string]*Player `json:"roster"`
	PlayerOrder    []string           `json:"playerOrder"`
	Age            int                `json:"age"`
	TurnNumber     int                `json:"turnNumber"`
	CurrentPlayer  string             `json:"currentPlayer"`
	FirstPlayer    string             `json:"firstPlayer"`
	LastPlayer     string             `json:"lastPlayer"`
	StarterChooser string             `json:"starterChooser"`
	Military       int                `json:"military"`
	Penalties      []int              `json:"penalties"`
	Board          []Slot             `json:"board"`
	AgeDecks       [3][]string        `json:"ageDecks"`
	Discard        []string           `json:"discard"`
	DraftPool      []string           `json:"draftPool"`
	DraftDeck      []string           `json:"draftDeck"`
	DraftStep      int                `json:"draftStep"`
	ProgressTokens []string           `json:"progressTokens"`
	HiddenTokens   []string           `json:"hiddenTokens"`
	Pending        []string           `json:"pending"`
	PendingKind    string             `json:"pendingKind"`
	PendingAgain   bool               `json:"pendingAgain"`
	Log            []Action           `json:"log"`
	Result         *Result            `json:"result,omitempty"`
	GameStartTime  time.Time          `json:"gameStartTime"`
	TurnDeadline   time.Time          `json:"turnDeadline"`
	NoHumanChecks  int                `json:"noHumanChecks"`
}

func emptyBoard() Board {
	return Board{Coins: 7, Cards: []string{}, Wonders: []string{}, Built: []string{}, Tokens: []string{}, Science: []string{}}
}
func cloneState(s *State) *State {
	b, _ := json.Marshal(s)
	var out State
	_ = json.Unmarshal(b, &out)
	return &out
}
func validateState(s *State) error {
	if s.RoomID == "" || s.OwnerID == "" || s.MaxPlayers != 2 || s.RandomSeed == 0 || (s.Visibility != "public" && s.Visibility != "private") {
		return errors.New("invalid 7 Wonders Duel room configuration: exactly two seats and private seed required")
	}
	if !slices.Contains([]string{StatusMatch, StatusWaiting, StatusDraft, StatusPlaying, StatusProgress, StatusResolve, StatusStarter, StatusEnd}, s.Status) || s.Roster == nil || len(s.Roster) > 2 || len(s.Roster) != len(s.PlayerOrder) || s.Age < 0 || s.Age > 3 || s.Military < -9 || s.Military > 9 {
		return errors.New("invalid 7 Wonders Duel state")
	}
	seen := map[string]bool{}
	seats := map[int]bool{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		if p == nil || p.PlayerID != id || seen[id] || seats[p.SeatIndex] || p.SeatIndex < 0 || p.SeatIndex > 1 || p.Board.Coins < 0 {
			return errors.New("invalid player state")
		}
		seen[id] = true
		seats[p.SeatIndex] = true
		for _, c := range p.Board.Cards {
			if _, ok := cards[c]; !ok {
				return errors.New("unknown building")
			}
		}
		for _, w := range p.Board.Wonders {
			if _, ok := wonders[w]; !ok {
				return errors.New("unknown wonder")
			}
		}
		for _, w := range p.Board.Built {
			if !slices.Contains(p.Board.Wonders, w) {
				return errors.New("unowned wonder")
			}
		}
		for _, t := range p.Board.Tokens {
			if _, ok := tokens[t]; !ok {
				return errors.New("unknown progress token")
			}
		}
	}
	if s.Status != StatusMatch && len(s.Roster) != 2 {
		return errors.New("two players required")
	}
	if s.Status != StatusMatch && s.Status != StatusWaiting && s.Status != StatusEnd && s.Roster[s.CurrentPlayer] == nil {
		return errors.New("invalid decision owner")
	}
	if builtCount(s) > 7 {
		return errors.New("at most seven wonders")
	}
	for i, slot := range s.Board {
		if slot.Index != i {
			return errors.New("invalid slot index")
		}
		if _, ok := cards[slot.CardID]; !ok {
			return errors.New("unknown board card")
		}
	}
	return nil
}
