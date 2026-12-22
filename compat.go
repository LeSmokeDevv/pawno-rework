package main

type ordered interface {
	~int | ~int32 | ~int64 | ~uint32 | ~float64
}

func min[T ordered](a T, rest ...T) T {
	for _, v := range rest {
		if v < a {
			a = v
		}
	}
	return a
}

func max[T ordered](a T, rest ...T) T {
	for _, v := range rest {
		if v > a {
			a = v
		}
	}
	return a
}
