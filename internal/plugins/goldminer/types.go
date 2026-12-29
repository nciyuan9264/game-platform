package goldminer

import "time"

const GameType = "goldminer"
const EngineVersion = "1.2.0"
const ReplaySchemaVersion = 1
const stepMS int64 = 20

type Rules struct {
	RoundSeconds            int   `json:"roundSeconds"`
	ShopSeconds             int   `json:"shopSeconds"`
	Targets                 []int `json:"targets"`
	CooperativeTargets      []int `json:"cooperativeTargets"`
	CooperativeSharedWallet bool  `json:"cooperativeSharedWallet"`
	InstantHooks            bool  `json:"instantHooks"`
}

func DefaultRules() Rules {
	return Rules{60, 20, []int{550, 1300, 2350, 3300, 4500, 5900, 7500, 9600}, []int{650, 1550, 2850, 3950, 5450, 7150, 9150, 11650}, true, true}
}

type Hook struct {
	Phase  string  `json:"phase"`
	Angle  float64 `json:"angle"`
	Length float64 `json:"length"`
	Speed  float64 `json:"speed"`
	ItemID int     `json:"itemID"`
	IdleAt int64   `json:"idleAt"`
}
type Player struct {
	UserID          string          `json:"userID"`
	PlayerID        string          `json:"playerID"`
	Name            string          `json:"name"`
	Seat            int             `json:"seat"`
	Online          bool            `json:"online"`
	AI              bool            `json:"ai"`
	Ready           bool            `json:"ready"`
	GameReady       bool            `json:"gameReady"`
	Eliminated      bool            `json:"eliminated"`
	EliminatedRound int             `json:"eliminatedRound"`
	Money           int             `json:"money"`
	Earned          int             `json:"earned"`
	RoundEarned     int             `json:"roundEarned"`
	Dynamite        int             `json:"dynamite"`
	Buffs           map[string]bool `json:"buffs"`
	NextBuffs       map[string]bool `json:"nextBuffs"`
	ShopReady       bool            `json:"shopReady"`
	Hook            Hook            `json:"hook"`
	AITargetID      int             `json:"aiTargetID,omitempty"`
	AIAimAngle      float64         `json:"aiAimAngle,omitempty"`
	AIThinkAt       int64           `json:"aiThinkAt,omitempty"`
}
type Mineral struct {
	ID      int     `json:"id"`
	Kind    string  `json:"kind"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	BaseX   float64 `json:"baseX"`
	Radius  float64 `json:"radius"`
	Value   int     `json:"value"`
	Speed   float64 `json:"speed"`
	Owner   string  `json:"owner"`
	Removed bool    `json:"removed"`
}
type Event struct {
	ID       int    `json:"id"`
	Round    int    `json:"round"`
	At       int64  `json:"at"`
	PlayerID string `json:"playerID"`
	Kind     string `json:"kind"`
	Value    int    `json:"value"`
}
type RoundResult struct {
	Round      int            `json:"round"`
	Target     int            `json:"target"`
	TeamMoney  int            `json:"teamMoney"`
	Passed     bool           `json:"passed"`
	Money      map[string]int `json:"money"`
	Earned     map[string]int `json:"earned"`
	Eliminated []string       `json:"eliminated"`
}
type Result struct {
	WinnerIDs []string       `json:"winnerIDs"`
	Ranks     map[string]int `json:"ranks"`
	Money     map[string]int `json:"money"`
	Reason    string         `json:"reason"`
}
type State struct {
	RoomID       string             `json:"roomID"`
	OwnerID      string             `json:"ownerID"`
	Status       string             `json:"status"`
	Mode         string             `json:"mode"`
	Visibility   string             `json:"visibility"`
	MaxPlayers   int                `json:"maxPlayers"`
	Seed         uint64             `json:"seed"`
	Rules        Rules              `json:"rules"`
	Players      map[string]*Player `json:"players"`
	Order        []string           `json:"order"`
	Round        int                `json:"round"`
	Participants int                `json:"participants"`
	Revision     int                `json:"revision"`
	At           int64              `json:"at"`
	RoundStart   int64              `json:"roundStart"`
	Deadline     int64              `json:"deadline"`
	StartedAt    time.Time          `json:"startedAt"`
	Minerals     []Mineral          `json:"minerals"`
	Events       []Event            `json:"events"`
	Rounds       []RoundResult      `json:"rounds"`
	Result       *Result            `json:"result,omitempty"`
	NoHumans     int                `json:"noHumans"`
}
type action struct {
	Angle    *float64 `json:"angle,omitempty"`
	AimAt    *int64   `json:"aimAt,omitempty"`
	Round    *int     `json:"round,omitempty"`
	Revision *int     `json:"revision,omitempty"`
	Item     string   `json:"item,omitempty"`
	Mode     string   `json:"mode,omitempty"`
	At       int64    `json:"at,omitempty"`
}
type ShopItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Price       int    `json:"price"`
	Description string `json:"description"`
}

var Shop = []ShopItem{{"dynamite", "炸药", 100, "丢弃自己正在回收的物品，库存跨回合保留"}, {"strength", "力量药水", 250, "下一回合回收速度提高 50%"}, {"clover", "幸运草", 150, "下一回合神秘袋更容易获得高额现金"}, {"rock", "石头收藏书", 100, "下一回合石头价值变为三倍"}, {"diamond", "钻石抛光剂", 300, "下一回合钻石价值提高 50%"}}
var roundNames = []string{"初探金脉", "乱石淘金", "钻石窄缝", "布袋诱惑", "穿行地鼠", "爆破矿场", "深层巨金", "矿脉决战"}

var aiNames = []string{"老矿工", "金豆", "石头", "小钻", "阿镐", "矿宝", "大金"}
