package hunao

import "slices"

// Private, replayable SplitMix64 with rejection sampling for unbiased dice.

func random(s *State, n uint64) uint64 {
	threshold := -n % n
	for {
		s.RandomCounter++
		z := s.RandomSeed + s.RandomCounter*0x9e3779b97f4a7c15
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		z ^= z >> 31
		if z >= threshold {
			return z % n
		}
	}
}
func shuffle(s *State, list []string) []string {
	out := slices.Clone(list)
	for i := len(out) - 1; i > 0; i-- {
		j := int(random(s, uint64(i+1)))
		out[i], out[j] = out[j], out[i]
	}
	return out
}
func rollOff(s *State) int {
	for {
		values := map[int][]int{}
		for p := range s.PlayerOrder {
			n := 1 + int(random(s, 6))
			values[n] = append(values[n], p)
		}
		for n := 6; n > 0; n-- {
			if len(values[n]) == 1 {
				return values[n][0]
			}
		}
	}
}
