package analyzer

// У кожній парі записано значення і кількість його появ.
func byLoop(values []int) []Repeat {
	var result []Repeat
	for i, v := range values {
		total := 0
		first := true
		for j, other := range values {
			if v == other {
				total++
				if j < i {
					first = false
				}
			}
		}
		if first && total > 1 {
			result = append(result, Repeat{v, total})
		}
	}
	return result
}

func byMap(values []int) []Repeat {
	freq := make(map[int]int)
	for _, v := range values {
		freq[v]++
	}
	var result []Repeat
	for _, v := range values {
		if freq[v] > 1 {
			result = append(result, Repeat{v, freq[v]})
			delete(freq, v)
		}
	}
	return result
}
