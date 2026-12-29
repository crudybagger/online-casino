package main

import "testing"

func TestSharedSettlement(t *testing.T) {
	b := newBoard(1000)
	a := &Player{Name: "A", Balance: 200}
	z := &Player{Name: "Z", Balance: 500}
	b.names[a.Name] = a
	b.names[z.Name] = z
	table := b.tables[2]
	table.draw = func() Outcome { return dice(4, 5) }
	q := Request{"dice", "High", table.Round, 101}
	if b.wager(a, q) != "" || b.wager(z, Request{"dice", "Low", table.Round, 200}) != "" {
		t.Fatal("valid bets rejected")
	}
	if b.wager(a, Request{"dice", "High", table.Round, 20}) == "" || a.Balance != 99 {
		t.Fatal("duplicate accepted")
	}
	b.advance(table.End - 1)
	if len(a.History) != 0 {
		t.Fatal("early draw")
	}
	end := table.End
	b.advance(end)
	b.advance(end)
	if a.Balance != 295 || z.Balance != 300 || len(a.History) != 1 || a.History[0].Result != z.History[0].Result || table.Recent[0].Total != 301 {
		t.Fatal(a, z)
	}
	if b.wager(a, q) == "" {
		t.Fatal("stale round accepted")
	}
}

func TestValidation(t *testing.T) {
	b := newBoard(1000)
	p := &Player{Balance: 100}
	for _, q := range []Request{{"roulette", "Green", 1, 50}, {"dice", "Low", 1, 10}, {"slots", "Spin", 1, 101}, {"slots", "Spin", 1, -5}, {"roulette", "37", 1, 20}} {
		if b.wager(p, q) == "" {
			t.Fatal(q)
		}
	}
	if topUp(p, -1) == "" || topUp(p, 10001) == "" || topUp(p, 500) != "" || p.Balance != 600 {
		t.Fatal(p)
	}
	if b.wager(p, Request{"slots", "Spin", 1, 501}) == "" {
		t.Fatal("over table limit")
	}
}

func TestModelDefaults(t *testing.T) {
	counts := map[string]int{}
	for n := 0; n < 37; n++ {
		for pick, rate := range pocket(n).rates {
			counts[pick] += rate
		}
	}
	for _, p := range roulettePicks() {
		if counts[p] != 3600 {
			t.Fatal(p)
		}
	}
	for _, p := range []string{"Low", "High"} {
		total := 0
		for a := 1; a <= 6; a++ {
			for b := 1; b <= 6; b++ {
				total += dice(a, b).rates[p]
			}
		}
		if total != 3525 {
			t.Fatal(p, total)
		}
	}
	weights := [6]int{}
	for n := 0; n < 100; n++ {
		weights[reel(n)]++
	}
	gross := 0
	for i, w := range weights {
		gross += w * w * w * pays[i]
	}
	if gross != 960016 {
		t.Fatal(gross)
	}
}
