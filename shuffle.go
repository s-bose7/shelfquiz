package main

import (
	"hash/fnv"
	"math/rand/v2"
)

// optionOrder: display position i shows stored option order[i]. Seeded by attempt and
// question, so each retake gets a new order that stays the same within the attempt
// without storing anything.
func optionOrder(attemptID, questionID int64, n int) []int {
	h := fnv.New64a()
	var b [16]byte
	for i := 0; i < 8; i++ {
		b[i], b[8+i] = byte(attemptID>>(8*i)), byte(questionID>>(8*i))
	}
	h.Write(b[:])
	return rand.New(rand.NewPCG(h.Sum64(), 0x5eed)).Perm(n)
}

func displayIndex(order []int, stored int) int {
	for i, s := range order {
		if s == stored {
			return i
		}
	}
	return -1
}
