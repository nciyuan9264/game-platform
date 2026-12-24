package carcassonne

// A–X are the conventional base-set tile references. Ports run clockwise from
// north. Fields use two half-edge ports per side, whose order reverses at seams.
type TileDef struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Count     int      `json:"count"`
	Edges     []string `json:"edges"`
	Cities    [][]int  `json:"cities"`
	Roads     [][]int  `json:"roads"`
	Fields    [][]int  `json:"fields"`
	Adjacent  [][]int  `json:"adjacent"`
	Monastery bool     `json:"monastery"`
	Shield    []int    `json:"shield"`
}

func def(id, name, edges string, count int, cities, roads, fields, adj [][]int, monastery bool, shield ...int) TileDef {
	e := []string{}
	for _, c := range edges {
		e = append(e, string(c))
	}
	if cities == nil {
		cities = [][]int{}
	}
	if roads == nil {
		roads = [][]int{}
	}
	if fields == nil {
		fields = [][]int{}
	}
	if adj == nil {
		adj = [][]int{}
	}
	if shield == nil {
		shield = []int{}
	}
	return TileDef{id, name, count, e, cities, roads, fields, adj, monastery, shield}
}

var Tiles = map[string]TileDef{
	"A": def("A", "修道院小径", "FFRF", 2, nil, [][]int{{2}}, [][]int{{0, 1, 2, 3, 4, 5, 6, 7}}, [][]int{{}}, true),
	"B": def("B", "草地修道院", "FFFF", 4, nil, nil, [][]int{{0, 1, 2, 3, 4, 5, 6, 7}}, [][]int{{}}, true),
	"C": def("C", "纹章城镇中心", "CCCC", 1, [][]int{{0, 1, 2, 3}}, nil, nil, nil, false, 0),
	"D": def("D", "城墙与小径", "CRFR", 4, [][]int{{0}}, [][]int{{1, 3}}, [][]int{{2, 7}, {3, 4, 5, 6}}, [][]int{{0}, {}}, false),
	"E": def("E", "城墙与草地", "CFFF", 5, [][]int{{0}}, nil, [][]int{{2, 3, 4, 5, 6, 7}}, [][]int{{0}}, false),
	"F": def("F", "纹章贯通城市", "CFCF", 2, [][]int{{0, 2}}, nil, [][]int{{2, 3}, {6, 7}}, [][]int{{0}, {0}}, false, 0),
	"G": def("G", "贯通城市", "CFCF", 1, [][]int{{0, 2}}, nil, [][]int{{2, 3}, {6, 7}}, [][]int{{0}, {0}}, false),
	"H": def("H", "相望的两座城", "CFCF", 3, [][]int{{0}, {2}}, nil, [][]int{{2, 3, 6, 7}}, [][]int{{0, 1}}, false),
	"I": def("I", "相邻的两座城", "CCFF", 2, [][]int{{0}, {1}}, nil, [][]int{{4, 5, 6, 7}}, [][]int{{0, 1}}, false),
	"J": def("J", "城边右弯小径", "CRRF", 3, [][]int{{0}}, [][]int{{1, 2}}, [][]int{{2, 5, 6, 7}, {3, 4}}, [][]int{{0}, {}}, false),
	"K": def("K", "城边左弯小径", "CFRR", 3, [][]int{{0}}, [][]int{{2, 3}}, [][]int{{2, 3, 4, 7}, {5, 6}}, [][]int{{0}, {}}, false),
	"L": def("L", "城边村庄岔路", "CRRR", 3, [][]int{{0}}, [][]int{{1}, {2}, {3}}, [][]int{{2, 7}, {3, 4}, {5, 6}}, [][]int{{0}, {}, {}}, false),
	"M": def("M", "纹章转角城墙", "CCFF", 2, [][]int{{0, 1}}, nil, [][]int{{4, 5, 6, 7}}, [][]int{{0}}, false, 0),
	"N": def("N", "转角城墙", "CCFF", 3, [][]int{{0, 1}}, nil, [][]int{{4, 5, 6, 7}}, [][]int{{0}}, false),
	"O": def("O", "纹章城外弯路", "CCRR", 2, [][]int{{0, 1}}, [][]int{{2, 3}}, [][]int{{4, 7}, {5, 6}}, [][]int{{0}, {}}, false, 0),
	"P": def("P", "城外弯路", "CCRR", 3, [][]int{{0, 1}}, [][]int{{2, 3}}, [][]int{{4, 7}, {5, 6}}, [][]int{{0}, {}}, false),
	"Q": def("Q", "纹章三面城墙", "CCCF", 1, [][]int{{0, 1, 2}}, nil, [][]int{{6, 7}}, [][]int{{0}}, false, 0),
	"R": def("R", "三面城墙", "CCCF", 3, [][]int{{0, 1, 2}}, nil, [][]int{{6, 7}}, [][]int{{0}}, false),
	"S": def("S", "纹章城门道路", "CCCR", 2, [][]int{{0, 1, 2}}, [][]int{{3}}, [][]int{{6}, {7}}, [][]int{{0}, {0}}, false, 0),
	"T": def("T", "城门道路", "CCCR", 1, [][]int{{0, 1, 2}}, [][]int{{3}}, [][]int{{6}, {7}}, [][]int{{0}, {0}}, false),
	"U": def("U", "田间直路", "RFRF", 8, nil, [][]int{{0, 2}}, [][]int{{0, 5, 6, 7}, {1, 2, 3, 4}}, [][]int{{}, {}}, false),
	"V": def("V", "转弯小径", "RRFF", 9, nil, [][]int{{0, 1}}, [][]int{{1, 2}, {0, 3, 4, 5, 6, 7}}, [][]int{{}, {}}, false),
	"W": def("W", "村庄三岔路", "RRFR", 4, nil, [][]int{{0}, {1}, {3}}, [][]int{{1, 2}, {3, 4, 5, 6}, {7, 0}}, [][]int{{}, {}, {}}, false),
	"X": def("X", "四方路口", "RRRR", 1, nil, [][]int{{0}, {1}, {2}, {3}}, [][]int{{1, 2}, {3, 4}, {5, 6}, {7, 0}}, [][]int{{}, {}, {}, {}}, false),
}
var directions = [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

func edges(t Tile) [4]string {
	out := [4]string{}
	for i, v := range Tiles[t.Type].Edges {
		out[(i+t.Rot)%4] = v
	}
	return out
}
func features(t Tile) []Feature {
	d := Tiles[t.Type]
	out := []Feature{}
	groups := [][][]int{d.Cities, d.Roads, d.Fields}
	kinds := []string{"city", "road", "field"}
	for k, group := range groups {
		for i, ports := range group {
			f := Feature{ID: featureID(kinds[k], i), Kind: kinds[k], Ports: []int{}, Adjacent: []int{}}
			for _, p := range ports {
				if k == 2 {
					f.Ports = append(f.Ports, (p+t.Rot*2)%8)
				} else {
					f.Ports = append(f.Ports, (p+t.Rot)%4)
				}
			}
			if k == 2 {
				f.Adjacent = d.Adjacent[i]
			}
			out = append(out, f)
		}
	}
	if d.Monastery {
		out = append(out, Feature{ID: "monastery:0", Kind: "monastery", Ports: []int{}, Adjacent: []int{}})
	}
	return out
}
