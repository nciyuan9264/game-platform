package cascadia

import (
	_ "embed"
	"encoding/json"
	"time"
)

const (
	GameType            = "cascadia"
	EngineVersion       = "cascadia-v1"
	ReplaySchemaVersion = 1
	StatusMatch         = "match"
	StatusWaiting       = "waiting"
	StatusPlaying       = "playing"
	StatusEnd           = "end"
	CommandCommit       = "game_commit_turn"
	CommandRefresh      = "game_refresh_wildlife"
	CommandConfigure    = "game_configure"
	CommandTimeout      = "turn_timeout"
)

var animals = []string{"bear", "elk", "salmon", "hawk", "fox"}
var habitats = []string{"forest", "mountain", "prairie", "wetland", "river"}

type Tile struct {
	ID       string   `json:"id"`
	Habitats []string `json:"habitats"`
	Wildlife []string `json:"wildlife"`
	Rotation int      `json:"rotation"`
}
type Cell struct {
	Tile
	Point
	Animal string `json:"animal,omitempty"`
}
type Score struct {
	Animals  map[string]int `json:"animals"`
	Habitats map[string]int `json:"habitats"`
	Bonuses  map[string]int `json:"bonuses"`
	Nature   int            `json:"nature"`
	Total    int            `json:"total"`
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
	Board       []Cell `json:"board"`
	Nature      int    `json:"nature"`
	Turns       int    `json:"turns"`
}
type Commit struct {
	TurnNumber  int `json:"turnNumber"`
	TileIndex   int `json:"tileIndex"`
	AnimalIndex int `json:"animalIndex"`
	Point
	Rotation      int  `json:"rotation"`
	AnimalQ       *int `json:"animalQ,omitempty"`
	AnimalR       *int `json:"animalR,omitempty"`
	DiscardAnimal bool `json:"discardAnimal"`
	UseNature     bool `json:"useNature"`
}
type Refresh struct {
	TurnNumber int   `json:"turnNumber"`
	Indices    []int `json:"indices"`
	UseNature  bool  `json:"useNature"`
}
type Action struct {
	ID         int     `json:"id"`
	TurnNumber int     `json:"turnNumber"`
	PlayerID   string  `json:"playerID"`
	Kind       string  `json:"kind"`
	Move       *Commit `json:"move,omitempty"`
	Cell       *Cell   `json:"cell,omitempty"`
	Animal     string  `json:"animal,omitempty"`
	NatureGain int     `json:"natureGain"`
	Automatic  bool    `json:"automatic"`
}
type Result struct {
	WinnerIDs []string       `json:"winnerIDs"`
	Scores    map[string]int `json:"scores"`
	Ranks     map[string]int `json:"ranks"`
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
	CurrentPlayer      string             `json:"currentPlayer"`
	TurnNumber         int                `json:"turnNumber"`
	CompletedTurns     int                `json:"completedTurns"`
	Cards              map[string]string  `json:"cards"`
	MarketTiles        []Tile             `json:"marketTiles"`
	MarketAnimals      []string           `json:"marketAnimals"`
	Deck               []Tile             `json:"deck"`
	Bag                []string           `json:"bag"`
	RemovedAnimals     []string           `json:"removedAnimals"`
	RemovedTiles       []Tile             `json:"removedTiles"`
	NatureSupply       int                `json:"natureSupply"`
	FreeRefreshUsed    bool               `json:"freeRefreshUsed"`
	Log                []Action           `json:"log"`
	Result             *Result            `json:"result,omitempty"`
	GameStartTime      time.Time          `json:"gameStartTime"`
	TurnDeadline       time.Time          `json:"turnDeadline"`
	TurnTimeoutSeconds int                `json:"turnTimeoutSeconds"`
	NoHumanChecks      int                `json:"noHumanChecks"`
}

//go:embed catalog.json
var catalogJSON []byte

var catalog = func() struct {
	Tiles    []Tile   `json:"tiles"`
	Starters [][]Tile `json:"starters"`
} {
	var v struct {
		Tiles    []Tile   `json:"tiles"`
		Starters [][]Tile `json:"starters"`
	}
	if err := json.Unmarshal(catalogJSON, &v); err != nil {
		panic(err)
	}
	return v
}()

func cloneState(s *State) *State {
	b, _ := json.Marshal(s)
	var out State
	_ = json.Unmarshal(b, &out)
	return &out
}
