package sevenwonders

// Catalog transcribes the classic base game. IDs are stable replay contracts;
// the prototype's curated decks are intentionally not used as rule data.
var cards = map[string]Card{}
var wonders = map[string]Wonder{}
var tokens = map[string]Token{}
var cardOrder []string
var wonderOrder = []string{"pyramids", "hanging-gardens", "colossus", "artemis", "great-library", "lighthouse", "appian-way", "sphinx", "circus-maximus", "mausoleum", "piraeus", "zeus"}
var tokenOrder = []string{"agriculture", "architecture", "economy", "law", "masonry", "mathematics", "philosophy", "strategy", "theology", "urbanism"}

func init() {
	add := func(age int, id, name, en, kind string, cost Resources, coins, points, shields int, science, chain, link string) {
		art := map[string]int{"brown": 1, "grey": 7, "blue": 6, "red": 3, "green": 4, "yellow": 5, "purple": 2}[kind]
		cards[id] = Card{ID: id, Name: name, English: en, Age: age, Kind: kind, Cost: cost, Coins: coins, Points: points, Shields: shields, Science: science, Chain: chain, Link: link, Art: art, Flex: []int{}, Discount: []int{}}
		cardOrder = append(cardOrder, id)
	}
	production := func(id string, r Resources) { c := cards[id]; c.Production = r; cards[id] = c }
	effect := func(id string, gain int, flex, discount []int, gainKind string, rate int, guild string) {
		c := cards[id]
		c.Gain = gain
		c.Flex = flex
		c.Discount = discount
		c.GainKind = gainKind
		c.GainRate = rate
		c.Guild = guild
		cards[id] = c
	}
	add(1, "lumber-yard", "伐木场", "LUMBER YARD", "brown", Resources{}, 0, 0, 0, "", "", "")
	production("lumber-yard", Resources{1, 0, 0, 0, 0})
	add(1, "logging-camp", "林业营地", "LOGGING CAMP", "brown", Resources{}, 1, 0, 0, "", "", "")
	production("logging-camp", Resources{1, 0, 0, 0, 0})
	add(1, "clay-pool", "黏土池", "CLAY POOL", "brown", Resources{}, 0, 0, 0, "", "", "")
	production("clay-pool", Resources{0, 0, 1, 0, 0})
	add(1, "clay-pit", "黏土坑", "CLAY PIT", "brown", Resources{}, 1, 0, 0, "", "", "")
	production("clay-pit", Resources{0, 0, 1, 0, 0})
	add(1, "quarry", "采石场", "QUARRY", "brown", Resources{}, 0, 0, 0, "", "", "")
	production("quarry", Resources{0, 1, 0, 0, 0})
	add(1, "stone-pit", "石坑", "STONE PIT", "brown", Resources{}, 1, 0, 0, "", "", "")
	production("stone-pit", Resources{0, 1, 0, 0, 0})
	add(1, "glassworks", "玻璃工坊", "GLASSWORKS", "grey", Resources{}, 1, 0, 0, "", "", "")
	production("glassworks", Resources{0, 0, 0, 1, 0})
	add(1, "press", "造纸坊", "PRESS", "grey", Resources{}, 1, 0, 0, "", "", "")
	production("press", Resources{0, 0, 0, 0, 1})
	add(1, "guard-tower", "瞭望塔", "GUARD TOWER", "red", Resources{}, 0, 0, 1, "", "", "")
	add(1, "stable", "马厩", "STABLE", "red", Resources{1, 0, 0, 0, 0}, 0, 0, 1, "", "horseshoe", "")
	add(1, "garrison", "驻军", "GARRISON", "red", Resources{0, 0, 1, 0, 0}, 0, 0, 1, "", "sword", "")
	add(1, "palisade", "栅栏", "PALISADE", "red", Resources{}, 2, 0, 1, "", "tower", "")
	add(1, "workshop", "工匠室", "WORKSHOP", "green", Resources{0, 0, 0, 0, 1}, 0, 1, 0, "compass", "", "")
	add(1, "apothecary", "药房", "APOTHECARY", "green", Resources{0, 0, 0, 1, 0}, 0, 1, 0, "wheel", "", "")
	add(1, "scriptorium", "抄写室", "SCRIPTORIUM", "green", Resources{}, 2, 0, 0, "quill", "book", "")
	add(1, "pharmacist", "药剂师", "PHARMACIST", "green", Resources{}, 2, 0, 0, "mortar", "bottle", "")
	add(1, "theater", "剧院", "THEATER", "blue", Resources{}, 0, 3, 0, "", "mask", "")
	add(1, "altar", "祭坛", "ALTAR", "blue", Resources{}, 0, 3, 0, "", "moon", "")
	add(1, "baths", "浴场", "BATHS", "blue", Resources{0, 1, 0, 0, 0}, 0, 3, 0, "", "water", "")
	for _, x := range []struct {
		id, name, en string
		r            int
	}{{"wood-reserve", "木材储备", "WOOD RESERVE", 0}, {"stone-reserve", "石料储备", "STONE RESERVE", 1}, {"clay-reserve", "黏土储备", "CLAY RESERVE", 2}} {
		add(1, x.id, x.name, x.en, "yellow", Resources{}, 3, 0, 0, "", "", "")
		effect(x.id, 0, nil, []int{x.r}, "", 0, "")
	}
	add(1, "tavern", "酒馆", "TAVERN", "yellow", Resources{}, 0, 0, 0, "", "jug", "")
	effect("tavern", 4, nil, nil, "", 0, "")
	add(2, "sawmill", "锯木厂", "SAWMILL", "brown", Resources{}, 2, 0, 0, "", "", "")
	production("sawmill", Resources{2, 0, 0, 0, 0})
	add(2, "brickyard", "制砖厂", "BRICKYARD", "brown", Resources{}, 2, 0, 0, "", "", "")
	production("brickyard", Resources{0, 0, 2, 0, 0})
	add(2, "shelf-quarry", "层岩采石场", "SHELF QUARRY", "brown", Resources{}, 2, 0, 0, "", "", "")
	production("shelf-quarry", Resources{0, 2, 0, 0, 0})
	add(2, "glass-blower", "吹玻璃坊", "GLASS-BLOWER", "grey", Resources{}, 0, 0, 0, "", "", "")
	production("glass-blower", Resources{0, 0, 0, 1, 0})
	add(2, "drying-room", "晾纸房", "DRYING ROOM", "grey", Resources{}, 0, 0, 0, "", "", "")
	production("drying-room", Resources{0, 0, 0, 0, 1})
	add(2, "walls", "城墙", "WALLS", "red", Resources{0, 2, 0, 0, 0}, 0, 0, 2, "", "", "")
	add(2, "barracks", "兵营", "BARRACKS", "red", Resources{}, 3, 0, 1, "", "", "sword")
	add(2, "horse-breeders", "骑兵训练场", "HORSE BREEDERS", "red", Resources{1, 0, 1, 0, 0}, 0, 0, 1, "", "", "horseshoe")
	add(2, "archery-range", "射箭场", "ARCHERY RANGE", "red", Resources{1, 1, 0, 0, 1}, 0, 0, 2, "", "target", "")
	add(2, "parade-ground", "阅兵场", "PARADE GROUND", "red", Resources{0, 0, 2, 1, 0}, 0, 0, 2, "", "helmet", "")
	add(2, "statue", "雕像", "STATUE", "blue", Resources{0, 0, 2, 0, 0}, 0, 4, 0, "", "column", "mask")
	add(2, "temple", "神庙", "TEMPLE", "blue", Resources{1, 0, 0, 0, 1}, 0, 4, 0, "", "sun", "moon")
	add(2, "aqueduct", "引水渠", "AQUEDUCT", "blue", Resources{0, 3, 0, 0, 0}, 0, 5, 0, "", "", "water")
	add(2, "rostrum", "讲坛", "ROSTRUM", "blue", Resources{1, 1, 0, 0, 0}, 0, 4, 0, "", "temple", "")
	add(2, "courthouse", "法院", "COURTHOUSE", "blue", Resources{2, 0, 0, 1, 0}, 0, 5, 0, "", "", "")
	add(2, "dispensary", "药剂所", "DISPENSARY", "green", Resources{0, 1, 2, 0, 0}, 0, 2, 0, "mortar", "", "bottle")
	add(2, "library", "图书馆", "LIBRARY", "green", Resources{1, 1, 0, 1, 0}, 0, 2, 0, "quill", "", "book")
	add(2, "laboratory", "实验室", "LABORATORY", "green", Resources{1, 0, 0, 2, 0}, 0, 1, 0, "compass", "lamp", "")
	add(2, "school", "学校", "SCHOOL", "green", Resources{1, 0, 0, 0, 2}, 0, 1, 0, "wheel", "harp", "")
	add(2, "forum", "商贸广场", "FORUM", "yellow", Resources{0, 0, 1, 0, 0}, 3, 0, 0, "", "", "")
	effect("forum", 0, []int{3, 4}, nil, "", 0, "")
	add(2, "caravansery", "商队驿站", "CARAVANSERY", "yellow", Resources{0, 0, 0, 1, 1}, 2, 0, 0, "", "", "")
	effect("caravansery", 0, []int{0, 1, 2}, nil, "", 0, "")
	add(2, "customs-house", "海关", "CUSTOMS HOUSE", "yellow", Resources{}, 4, 0, 0, "", "", "")
	effect("customs-house", 0, nil, []int{3, 4}, "", 0, "")
	add(2, "brewery", "酿酒厂", "BREWERY", "yellow", Resources{}, 0, 0, 0, "", "barrel", "")
	effect("brewery", 6, nil, nil, "", 0, "")
	add(3, "arsenal", "军械库", "ARSENAL", "red", Resources{2, 0, 3, 0, 0}, 0, 0, 3, "", "", "")
	add(3, "pretorium", "统帅府", "PRETORIUM", "red", Resources{}, 8, 0, 3, "", "", "")
	add(3, "fortifications", "堡垒", "FORTIFICATIONS", "red", Resources{0, 2, 1, 0, 1}, 0, 0, 2, "", "", "tower")
	add(3, "siege-workshop", "攻城工坊", "SIEGE WORKSHOP", "red", Resources{3, 0, 0, 1, 0}, 0, 0, 2, "", "", "target")
	add(3, "circus", "竞技场军营", "CIRCUS", "red", Resources{0, 2, 2, 0, 0}, 0, 0, 2, "", "", "helmet")
	add(3, "palace", "宫殿", "PALACE", "blue", Resources{1, 1, 1, 2, 0}, 0, 7, 0, "", "", "")
	add(3, "town-hall", "市政厅", "TOWN HALL", "blue", Resources{2, 3, 0, 0, 0}, 0, 7, 0, "", "", "")
	add(3, "obelisk", "方尖碑", "OBELISK", "blue", Resources{0, 2, 0, 1, 0}, 0, 5, 0, "", "", "")
	add(3, "gardens", "花园", "GARDENS", "blue", Resources{2, 0, 2, 0, 0}, 0, 6, 0, "", "", "column")
	add(3, "pantheon", "万神庙", "PANTHEON", "blue", Resources{1, 0, 1, 0, 2}, 0, 6, 0, "", "", "sun")
	add(3, "senate", "元老院", "SENATE", "blue", Resources{0, 1, 2, 0, 1}, 0, 5, 0, "", "", "temple")
	add(3, "academy", "学院", "ACADEMY", "green", Resources{1, 1, 0, 2, 0}, 0, 3, 0, "sundial", "", "")
	add(3, "study", "研究室", "STUDY", "green", Resources{2, 0, 0, 1, 1}, 0, 3, 0, "sundial", "", "")
	add(3, "university", "大学", "UNIVERSITY", "green", Resources{0, 0, 2, 1, 1}, 0, 2, 0, "astrolabe", "", "harp")
	add(3, "observatory", "天文台", "OBSERVATORY", "green", Resources{0, 1, 0, 0, 2}, 0, 2, 0, "astrolabe", "", "lamp")
	add(3, "chamber-of-commerce", "商会", "CHAMBER OF COMMERCE", "yellow", Resources{0, 0, 0, 0, 2}, 0, 3, 0, "", "", "")
	effect("chamber-of-commerce", 0, nil, nil, "grey", 3, "")
	add(3, "port", "港口", "PORT", "yellow", Resources{1, 0, 0, 1, 1}, 0, 3, 0, "", "", "")
	effect("port", 0, nil, nil, "brown", 2, "")
	add(3, "armory", "武器商行", "ARMORY", "yellow", Resources{0, 2, 0, 1, 0}, 0, 3, 0, "", "", "")
	effect("armory", 0, nil, nil, "red", 1, "")
	add(3, "lighthouse-market", "商贸灯塔", "LIGHTHOUSE", "yellow", Resources{0, 0, 2, 1, 0}, 0, 3, 0, "", "", "jug")
	effect("lighthouse-market", 0, nil, nil, "yellow", 1, "")
	add(3, "arena", "竞技场", "ARENA", "yellow", Resources{1, 1, 1, 0, 0}, 0, 3, 0, "", "", "barrel")
	effect("arena", 0, nil, nil, "wonder", 2, "")
	for _, x := range []struct {
		id, name, en, guild string
		cost                Resources
	}{
		{"merchants-guild", "商人行会", "MERCHANTS GUILD", "yellow", Resources{1, 0, 1, 1, 1}},
		{"shipowners-guild", "船主行会", "SHIPOWNERS GUILD", "raw", Resources{0, 1, 1, 1, 1}},
		{"builders-guild", "建筑师行会", "BUILDERS GUILD", "wonder", Resources{1, 2, 1, 1, 0}},
		{"magistrates-guild", "执政官行会", "MAGISTRATES GUILD", "blue", Resources{2, 0, 1, 0, 1}},
		{"scientists-guild", "科学家行会", "SCIENTISTS GUILD", "green", Resources{2, 0, 2, 0, 0}},
		{"moneylenders-guild", "放贷人行会", "MONEYLENDERS GUILD", "coins", Resources{2, 2, 0, 0, 0}},
		{"tacticians-guild", "战术家行会", "TACTICIANS GUILD", "red", Resources{0, 2, 1, 0, 1}},
	} {
		add(3, x.id, x.name, x.en, "purple", x.cost, 0, 0, 0, "", "", "")
		effect(x.id, 0, nil, nil, "", 0, x.guild)
	}
	for _, w := range []Wonder{
		{ID: "pyramids", Name: "金字塔", English: "THE PYRAMIDS", Cost: Resources{0, 3, 0, 0, 1}, Points: 9, Art: 0},
		{ID: "hanging-gardens", Name: "空中花园", English: "THE HANGING GARDENS", Cost: Resources{2, 0, 0, 1, 1}, Points: 3, Gain: 6, Again: true, Art: 1},
		{ID: "colossus", Name: "罗德岛巨像", English: "THE COLOSSUS", Cost: Resources{0, 0, 3, 1, 0}, Points: 3, Shields: 2, Art: 2},
		{ID: "artemis", Name: "阿尔忒弥斯神庙", English: "THE TEMPLE OF ARTEMIS", Cost: Resources{1, 1, 0, 1, 1}, Gain: 12, Again: true, Art: 3},
		{ID: "great-library", Name: "亚历山大图书馆", English: "THE GREAT LIBRARY", Cost: Resources{3, 0, 0, 1, 1}, Points: 4, Special: "library", Art: 4},
		{ID: "lighthouse", Name: "亚历山大灯塔", English: "THE GREAT LIGHTHOUSE", Cost: Resources{0, 1, 0, 0, 2}, Points: 4, Flex: []int{0, 1, 2}, Art: 5},
		{ID: "appian-way", Name: "阿庇亚大道", English: "THE APPIAN WAY", Cost: Resources{0, 2, 2, 0, 1}, Points: 3, Gain: 3, Loss: 3, Again: true, Art: 6},
		{ID: "sphinx", Name: "狮身人面像", English: "THE SPHINX", Cost: Resources{0, 1, 1, 2, 0}, Points: 6, Again: true, Art: 7},
		{ID: "circus-maximus", Name: "大竞技场", English: "CIRCUS MAXIMUS", Cost: Resources{1, 2, 0, 1, 0}, Points: 3, Shields: 1, Special: "destroy_grey", Art: -1},
		{ID: "mausoleum", Name: "摩索拉斯陵墓", English: "THE MAUSOLEUM", Cost: Resources{0, 0, 2, 2, 1}, Points: 2, Special: "discard", Art: -1},
		{ID: "piraeus", Name: "比雷埃夫斯港", English: "PIRAEUS", Cost: Resources{2, 1, 1, 0, 0}, Points: 2, Again: true, Flex: []int{3, 4}, Art: -1},
		{ID: "zeus", Name: "宙斯神像", English: "THE STATUE OF ZEUS", Cost: Resources{1, 0, 1, 0, 2}, Points: 3, Shields: 1, Special: "destroy_brown", Art: -1},
	} {
		wonders[w.ID] = w
	}
	for _, t := range []Token{
		{"agriculture", "农业", "立即获得 6 金币与 4 分。", 4, 6}, {"architecture", "建筑学", "未来修建奇迹时减免任意两份资源。", 0, 0},
		{"economy", "经济", "获得对方购买资源实际支付的金币；不含建筑固定金币费用。", 0, 0}, {"law", "法律", "获得第七种独立科技符号。", 0, 0},
		{"masonry", "石工", "未来建造蓝色建筑时减免任意两份资源。", 0, 0}, {"mathematics", "数学", "终局每枚进步标记计 3 分，包含自身。", 0, 0},
		{"philosophy", "哲学", "获得 7 分。", 7, 0}, {"strategy", "战略", "未来建造红色建筑额外获得一面盾牌。", 0, 0},
		{"theology", "神学", "未来修建的奇迹均获得再行动一次。", 0, 0}, {"urbanism", "城市规划", "立即获得 6 金币；每次连锁免费建造再获得 4 金币。", 0, 6},
	} {
		tokens[t.ID] = t
	}
}
