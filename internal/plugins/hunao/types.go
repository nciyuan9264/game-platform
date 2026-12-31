package hunao

import "time"

const (
	GameType            = "hunao"
	EngineVersion       = "hunao-v1"
	ReplaySchemaVersion = 1
	turnTimeout         = 120 * time.Second
)

type Athlete struct {
	ID      string
	Name    string
	Ability string
	Detail  string
}
type Player struct {
	UserID      string   `json:"userID,omitempty"`
	PlayerID    string   `json:"playerID"`
	DisplayName string   `json:"displayName,omitempty"`
	Online      bool     `json:"online"`
	Ready       bool     `json:"ready"`
	GameReady   bool     `json:"gameReady"`
	AI          bool     `json:"ai"`
	SeatIndex   int      `json:"seatIndex"`
	Team        []string `json:"team"`
	Used        []string `json:"used"`
	Lineup      string   `json:"lineup,omitempty"`
	NextReady   bool     `json:"nextReady"`
	Score       int      `json:"score"`
	RoundScores []int    `json:"roundScores"`
}
type Racer struct {
	Player           int    `json:"player"`
	ID               string `json:"id"`
	Pos              int    `json:"pos"`
	Tripped          bool   `json:"tripped"`
	Rank             int    `json:"rank"`
	Points           int    `json:"points"`
	Eliminated       bool   `json:"eliminated"`
	EliminationOrder int    `json:"eliminationOrder"`
	Awards           []int  `json:"awards"`
	TurnsTaken       int    `json:"turnsTaken"`
	Borrowed         string `json:"borrowed,omitempty"`
	CopyTarget       *int   `json:"copyTarget,omitempty"`
	CopiedPower      string `json:"copiedPower,omitempty"`
	LeadKey          string `json:"leadKey,omitempty"`
	Prediction       *int   `json:"prediction,omitempty"`
}
type Dice struct {
	Player int `json:"player"`
	Value  int `json:"value"`
}
type Event struct {
	Serial   int              `json:"serial"`
	Title    string           `json:"title"`
	Text     string           `json:"text"`
	Kind     string           `json:"kind"`
	Source   string           `json:"source,omitempty"`
	Actor    *int             `json:"actor,omitempty"`
	Ability  string           `json:"ability,omitempty"`
	Motion   string           `json:"motion,omitempty"`
	Dice     []Dice           `json:"dice"`
	Paths    map[string][]int `json:"paths"`
	Snapshot []Racer          `json:"snapshot"`
}
type Option struct {
	Value     string `json:"value"`
	Label     string `json:"label"`
	Hint      string `json:"hint,omitempty"`
	AthleteID string `json:"athleteId,omitempty"`
	Player    *int   `json:"player,omitempty"`
}
type Decision struct {
	Key     int      `json:"key"`
	Kind    string   `json:"kind"`
	Actor   int      `json:"actor"`
	Title   string   `json:"title"`
	Text    string   `json:"text"`
	Options []Option `json:"options"`
	Resume  Task     `json:"resume"`
}
type Champion struct {
	ID     string `json:"id"`
	Player int    `json:"player"`
	Lap    int    `json:"lap"`
}
type Spec struct {
	P      int  `json:"p"`
	N      int  `json:"n"`
	Follow *int `json:"follow,omitempty"`
}
type Target struct {
	P  int `json:"p"`
	To int `json:"to"`
}
type Plan struct {
	Spec
	From    int   `json:"from"`
	To      int   `json:"to"`
	Raw     int   `json:"raw"`
	Route   []int `json:"route"`
	Skips   []int `json:"skips"`
	Limiter *int  `json:"limiter,omitempty"`
}

// Tasks remain data across snapshots. No callback or random result is stored in a client view.
type Task struct {
	Type          string   `json:"type"`
	P             int      `json:"p"`
	N             int      `json:"n"`
	To            int      `json:"to"`
	Ability       string   `json:"ability,omitempty"`
	Source        string   `json:"source,omitempty"`
	Answer        string   `json:"answer,omitempty"`
	Text          string   `json:"text,omitempty"`
	Key           string   `json:"key,omitempty"`
	Op            string   `json:"op,omitempty"`
	Trace         []string `json:"trace"`
	Seen          []string `json:"seen"`
	Steps         []Task   `json:"steps"`
	Specs         []Spec   `json:"specs"`
	Targets       []Target `json:"targets"`
	TargetPlayers []int    `json:"targetPlayers"`
	Arrivals      []Target `json:"arrivals"`
	Plans         []Plan   `json:"plans"`
	Before        []Racer  `json:"before"`
	Asked         []int    `json:"asked"`
	Done          []int    `json:"done"`
	Offered       []int    `json:"offered"`
	Main          bool     `json:"main"`
	InsideMove    bool     `json:"insideMove"`
	Force         *int     `json:"force,omitempty"`
	Dice          []Dice   `json:"dice"`
}
type TurnContext struct {
	Player           int  `json:"player"`
	StartPos         int  `json:"startPos"`
	HareSkip         bool `json:"hareSkip"`
	Die              int  `json:"die"`
	Prediction       *int `json:"prediction,omitempty"`
	Amount           int  `json:"amount"`
	UsedDice         bool `json:"usedDice"`
	MagicianRerolls  int  `json:"magicianRerolls"`
	MerchantRerolled bool `json:"merchantRerolled"`
	Cancelled        bool `json:"cancelled"`
	Rocket           bool `json:"rocket"`
	NextPlayer       *int `json:"nextPlayer,omitempty"`
	AwaitingMain     bool `json:"awaitingMain"`
	CopyChanged      bool `json:"copyChanged"`
}
type Race struct {
	Racers       []Racer        `json:"racers"`
	Turn         int            `json:"turn"`
	Lap          int            `json:"lap"`
	TurnCount    int            `json:"turnCount"`
	Ranked       []int          `json:"ranked"`
	Done         bool           `json:"done"`
	Wild         bool           `json:"wild"`
	Phase        string         `json:"phase"`
	Queue        []Task         `json:"queue"`
	Pending      *Decision      `json:"pending,omitempty"`
	Context      *TurnContext   `json:"context,omitempty"`
	Deck         []string       `json:"deck"`
	Champions    []Champion     `json:"champions"`
	Bank         []int          `json:"bank"`
	Serial       int            `json:"serial"`
	Eliminations int            `json:"eliminations"`
	EndReason    string         `json:"endReason,omitempty"`
	DuelDeclines map[int]string `json:"duelDeclines"`
	History      []Event        `json:"history"`
}
type Result struct {
	WinnerIDs []string       `json:"winnerIDs"`
	Ranks     map[string]int `json:"ranks"`
	Scores    map[string]int `json:"scores"`
	Reason    string         `json:"reason"`
}
type State struct {
	Phase         string             `json:"phase"`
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
	TurnNumber    int                `json:"turnNumber"`
	PhaseVersion  int                `json:"phaseVersion"`
	Mode          string             `json:"mode"`
	Schedule      string             `json:"schedule"`
	Deck          []string           `json:"deck"`
	Pool          []string           `json:"pool"`
	DraftOrder    []string           `json:"draftOrder"`
	DraftIndex    int                `json:"draftIndex"`
	DraftRound    int                `json:"draftRound"`
	DraftStarter  int                `json:"draftStarter"`
	Lap           int                `json:"lap"`
	Starter       int                `json:"starter"`
	Race          *Race              `json:"race,omitempty"`
	Champions     []Champion         `json:"champions"`
	Result        *Result            `json:"result,omitempty"`
	GameStartTime time.Time          `json:"gameStartTime"`
	TurnDeadline  time.Time          `json:"turnDeadline"`
	NoHumanChecks int                `json:"noHumanChecks"`
}
type actionPayload struct {
	TurnNumber   *int   `json:"turnNumber"`
	PhaseVersion *int   `json:"phaseVersion"`
	DecisionKey  *int   `json:"decisionKey,omitempty"`
	AthleteID    string `json:"athleteID,omitempty"`
	Answer       string `json:"answer,omitempty"`
	Mode         string `json:"mode,omitempty"`
	Schedule     string `json:"schedule,omitempty"`
}
