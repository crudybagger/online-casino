package main

import (
	"crypto/rand"
	"math/big"
	"strconv"
	"strings"
)

type Game struct {
	ID, Name, Rules   string
	Min, Max, Seconds int
	Picks             []string
	draw              func() Outcome
}
type Outcome struct {
	Label string
	// Gross return as a percentage of stake, keyed by winning pick.
	rates map[string]int
}

func roll(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err)
	}
	return int(v.Int64())
}

var symbols = []string{"Cherry", "Lemon", "Bell", "Bar", "Seven", "Diamond"}
var pays = []int{11, 17, 28, 55, 102, 250}

func reel(n int) int {
	for i, cutoff := range []int{32, 56, 74, 86, 94} {
		if n < cutoff {
			return i
		}
	}
	return 5
}
func slots() Outcome {
	a, b, c := reel(roll(100)), reel(roll(100)), reel(roll(100))
	rate := 0
	if a == b && b == c {
		rate = pays[a] * 100
	}
	return Outcome{strings.Join([]string{symbols[a], symbols[b], symbols[c]}, " · "), map[string]int{"Spin": rate}}
}

func pocket(n int) Outcome {
	color := "Black"
	switch n {
	case 0:
		color = "Green"
	case 1, 3, 5, 7, 9, 12, 14, 16, 18, 19, 21, 23, 25, 27, 30, 32, 34, 36:
		color = "Red"
	}
	num := strconv.Itoa(n)
	return Outcome{num + " " + color, map[string]int{num: 3600, color: 200}}
}
func roulettePicks() []string {
	p := []string{"Red", "Black"}
	for i := 0; i <= 36; i++ {
		p = append(p, strconv.Itoa(i))
	}
	return p
}
func dice(a, b int) Outcome {
	label := strconv.Itoa(a) + " + " + strconv.Itoa(b) + " = " + strconv.Itoa(a+b)
	if a+b == 7 {
		return Outcome{label + " · Push", map[string]int{"High": 100, "Low": 100}}
	}
	side := "Low"
	if a+b > 7 {
		side = "High"
	}
	return Outcome{label + " · " + side, map[string]int{side: 195}}
}

var games = []Game{
	{"slots", "Classic Slots", "Match all three reels. Gross returns: Cherry 11×, Lemon 17×, Bell 28×, Bar 55×, Seven 102×, Diamond 250×. All other combinations lose.", 10, 500, 20, []string{"Spin"}, slots},
	{"roulette", "Roulette", "European wheel, 37 pockets. Red or black returns 2×. An exact number returns 36×. Zero wins only on a direct bet.", 10, 1000, 30, roulettePicks(), func() Outcome { return pocket(roll(37)) }},
	{"dice", "High Low Dice", "Two dice: Low wins on 2–6, High on 8–12. Seven returns your stake. Wins pay 1.95×, rounded down to whole credits.", 20, 2000, 15, []string{"Low", "High"}, func() Outcome { return dice(roll(6)+1, roll(6)+1) }},
}
