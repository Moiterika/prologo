package napoleon_test

import (
	"math/rand"
	"strings"
	"testing"

	"hearts/internal/cards"
	ngame "hearts/internal/game/napoleon"
	nrules "hearts/internal/rules/napoleon"
)

// autoPlay は「人間の席」も含めて全員をランダムに動かし、1 卓を最後まで進める。
func autoPlay(t *testing.T, g *ngame.Game, engine *nrules.Engine, rng *rand.Rand) {
	t.Helper()
	autoPlayWith(t, g, rng, nil)
}

// autoPlayWith は autoPlay と同じだが、1 手進めるごとに check を呼ぶ。
func autoPlayWith(t *testing.T, g *ngame.Game, rng *rand.Rand, check func()) {
	t.Helper()
	for step := 0; step < 5000; step++ {
		if check != nil {
			check()
		}
		switch g.Phase() {
		case ngame.PhaseGameOver:
			return
		case ngame.PhaseBidding:
			bids, err := g.AvailableBids()
			if err != nil {
				t.Fatal(err)
			}
			// たまに宣言し、たいていはパスする
			if len(bids) > 0 && rng.Intn(4) == 0 {
				b := bids[rng.Intn(min(len(bids), 4))]
				if err := g.SubmitBid(b.Count, b.Suit, false); err != nil {
					t.Fatalf("SubmitBid: %v", err)
				}
			} else if err := g.SubmitBid(0, "", true); err != nil {
				t.Fatalf("SubmitBid(pass): %v", err)
			}
		case ngame.PhaseNaming:
			choices := g.AideChoices()
			if len(choices) == 0 {
				t.Fatal("副官の候補がありません")
			}
			c := choices[rng.Intn(len(choices))]
			if err := g.SubmitAide(c.Suit, c.Rank); err != nil {
				t.Fatalf("SubmitAide: %v", err)
			}
		case ngame.PhaseDiscarding:
			nums := make([]int, 0, g.WidowSize())
			for i := 1; i <= g.WidowSize(); i++ {
				nums = append(nums, i)
			}
			if err := g.SubmitDiscard(nums); err != nil {
				t.Fatalf("SubmitDiscard: %v", err)
			}
		case ngame.PhasePlaying:
			legal, err := g.LegalCards()
			if err != nil {
				t.Fatal(err)
			}
			if len(legal) == 0 {
				t.Fatal("人間の手番なのに出せるカードがありません")
			}
			hand := g.Hand()
			pick := legal[rng.Intn(len(legal))]
			n := cards.IndexOf(hand, pick)
			if n < 0 {
				t.Fatalf("選んだカード %v が手札にありません", cards.Label(pick))
			}
			if err := g.PlayCard(n + 1); err != nil {
				t.Fatalf("PlayCard: %v", err)
			}
		case ngame.PhaseTrickDone, ngame.PhaseRoundDone:
			if err := g.Next(); err != nil {
				t.Fatalf("Next: %v", err)
			}
		default:
			t.Fatalf("知らない局面です: %s", g.Phase())
		}
	}
	t.Fatal("5000 手進めても終わりませんでした")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestPlayThroughDefault(t *testing.T) {
	engine, err := nrules.New("")
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(11))
	g, err := ngame.New(engine, rng, 3, nrules.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	autoPlay(t, g, engine, rng)

	if g.Phase() != ngame.PhaseGameOver {
		t.Fatalf("最後まで進みませんでした: %s", g.Phase())
	}
	// 『12人目のナポレオン』方式はゼロサム
	total := 0
	for _, s := range g.Scores() {
		total += s
	}
	if total != 0 {
		t.Errorf("得点の合計が 0 ではなく %d (ゼロサムのはず)", total)
	}
}

func TestPlayThroughWithLocalRules(t *testing.T) {
	presets := map[string]func(*nrules.Options){
		"ジョーカー最強+請求": func(o *nrules.Options) {
			o.JokerRule = "top"
			o.JokerFree = "on"
			o.JokerLead = "trump"
			o.JokerDemand = "on"
			o.Yoromeki = "return"
			o.MightyExempt = "on"
		},
		"セイムツーなし4人": func(o *nrules.Options) {
			o.Players = 4
			o.SameTwo = "off"
			o.MinBid = 12
			o.Scoring = "wikipedia"
		},
		"6人・逆転スラム": func(o *nrules.Options) {
			o.Players = 6
			o.Slam = "reverse"
			o.JokerRule = "bottom"
			o.JokerFree = "on"
		},
		"最低14枚": func(o *nrules.Options) {
			o.MinBid = 14
			o.SameTwo = "not_trump"
			o.Slam = "double"
		},
	}

	for name, tweak := range presets {
		t.Run(name, func(t *testing.T) {
			engine, err := nrules.New("")
			if err != nil {
				t.Fatal(err)
			}
			o := nrules.DefaultOptions()
			tweak(&o)
			rng := rand.New(rand.NewSource(23))
			g, err := ngame.New(engine, rng, 2, o)
			if err != nil {
				t.Fatal(err)
			}
			autoPlay(t, g, engine, rng)
			if g.Phase() != ngame.PhaseGameOver {
				t.Fatalf("最後まで進みませんでした: %s", g.Phase())
			}
		})
	}
}

// 10 トリックで 20 枚の絵札が全て誰かに渡る。
func TestAllPointCardsAreTaken(t *testing.T) {
	engine, err := nrules.New("")
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(5))
	g, err := ngame.New(engine, rng, 1, nrules.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	autoPlay(t, g, engine, rng)

	taken, err := g.TakenPoints()
	if err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, n := range taken {
		sum += n
	}
	// 埋め札に絵札が伏せられている場合があるので、20 枚を超えることはない
	if sum > g.MaxPoints() {
		t.Errorf("取られた絵札が %d 枚で 20 枚を超えています", sum)
	}
	if sum < g.MaxPoints()-g.WidowSize() {
		t.Errorf("取られた絵札が %d 枚しかありません (埋め札は %d 枚)", sum, g.WidowSize())
	}
}

// ナポレオンと副官が決まり、精算で副官が明かされる。
func TestNapoleonAndAideAreDecided(t *testing.T) {
	engine, err := nrules.New("")
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(17))
	g, err := ngame.New(engine, rng, 1, nrules.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	autoPlay(t, g, engine, rng)

	if g.NapoleonSeat() < 0 {
		t.Fatal("ナポレオンが決まっていません")
	}
	if g.Bid() == nil {
		t.Fatal("宣言が残っていません")
	}
	if !g.AideRevealed() {
		t.Error("精算後は副官が明かされているはず")
	}
	if !g.Solo() && g.AideSeat() == g.NapoleonSeat() {
		t.Error("副官がナポレオン自身になっています")
	}
	if g.Trump() != g.Bid().Suit {
		t.Errorf("切り札 %s が宣言 %s と一致していません", g.Trump(), g.Bid().Label())
	}
}

// 副官の有無と正体は、指名カードが場に出るまで明かさない。
// 副官なしのゲーム (指名カードが埋め札やナポレオンの手札にある) でも、
// 冒頭で「副官なし」と分かってしまってはいけない。
func TestAideStaysHiddenUntilCardIsPlayed(t *testing.T) {
	engine, err := nrules.New("")
	if err != nil {
		t.Fatal(err)
	}
	soloRounds := 0
	for seed := int64(1); seed <= 40; seed++ {
		rng := rand.New(rand.NewSource(seed))
		g, err := ngame.New(engine, rng, 3, nrules.DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		seen := map[nrules.Card]bool{}
		countedSolo := false
		autoPlayWith(t, g, rng, func() {
			switch g.Phase() {
			case ngame.PhaseBidding:
				seen = map[nrules.Card]bool{}
				countedSolo = false
			case ngame.PhasePlaying, ngame.PhaseTrickDone:
				for _, c := range g.Played() {
					seen[c] = true
				}
				if g.Solo() && !countedSolo {
					soloRounds++
					countedSolo = true
				}
				if g.AideRevealed() && !seen[g.AideCard()] {
					t.Fatalf("seed %d: 指名カード %s が出る前に副官が明かされています (副官なし=%v)",
						seed, cards.Label(g.AideCard()), g.Solo())
				}
				if strings.Contains(g.Notice(), "副官なし") && !seen[g.AideCard()] {
					t.Fatalf("seed %d: 指名カードが出る前に副官なしと知らされています: %s", seed, g.Notice())
				}
			}
		})
	}
	if soloRounds == 0 {
		t.Log("副官なしのゲームが一度も起きませんでした (シードを増やすと確かめられます)")
	}
}

// 手札は ♠♥♦♣ の順に並び、各マークの中では A が右端 (いちばん後ろ) に来る。
func TestHandSortPutsAceOnTheRight(t *testing.T) {
	engine, err := nrules.New("")
	if err != nil {
		t.Fatal(err)
	}
	g, err := ngame.New(engine, rand.New(rand.NewSource(7)), 1, nrules.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}

	suitOrder := map[string]int{"s": 0, "h": 1, "d": 2, "c": 3, cards.JokerSuit: 4}
	rankOrder := map[string]int{
		"2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7, "8": 8, "9": 9,
		"10": 10, "j": 11, "q": 12, "k": 13, "a": 14,
	}

	hand := g.Hand()
	if len(hand) < 2 {
		t.Fatalf("手札が %d 枚しかありません", len(hand))
	}
	for i := 1; i < len(hand); i++ {
		prev, cur := hand[i-1], hand[i]
		if suitOrder[prev.Suit] > suitOrder[cur.Suit] {
			t.Fatalf("マークの並びが ♠♥♦♣ の順ではありません: %s の後に %s",
				cards.Label(prev), cards.Label(cur))
		}
		if prev.Suit == cur.Suit && rankOrder[prev.Rank] > rankOrder[cur.Rank] {
			t.Errorf("同じマークの中は弱い順のはずが、%s の後に %s",
				cards.Label(prev), cards.Label(cur))
		}
	}
}

// 伏せ直した埋め札の扱い。どの設定でも、取られた絵札と誰も取らなかった
// 伏せ札の絵札を合わせると 20 枚ちょうどになる。取る人は設定どおりで、
// 表にした札は伏せ札の中の絵札に一致する。
func TestWidowRules(t *testing.T) {
	for _, rule := range []string{"none", "last_trick", "napoleon"} {
		for _, reveal := range []string{"off", "on"} {
			t.Run(rule+"/"+reveal, func(t *testing.T) {
				engine, err := nrules.New("")
				if err != nil {
					t.Fatal(err)
				}
				o := nrules.DefaultOptions()
				o.WidowRule = rule
				o.WidowReveal = reveal
				rng := rand.New(rand.NewSource(31))
				const games = 8
				g, err := ngame.New(engine, rng, games, o)
				if err != nil {
					t.Fatal(err)
				}

				rounds, withPoints, revealedRounds := 0, 0, 0
				lastRound := 0
				autoPlayWith(t, g, rng, func() {
					switch g.Phase() {
					case ngame.PhasePlaying, ngame.PhaseTrickDone:
						checkRevealed(t, g, engine, reveal)
						if len(g.RevealedWidow()) > 0 && g.TrickNo() == 1 && len(g.Played()) <= 1 {
							revealedRounds++
						}
					case ngame.PhaseRoundDone:
						if lastRound == g.GameNo() {
							return
						}
						lastRound = g.GameNo()
						rounds++
						if g.WidowPoints() > 0 {
							withPoints++
						}
						checkWidowSettled(t, g, engine, rule)
					}
				})
				if rounds != games {
					t.Fatalf("精算を %d 回確かめるはずが %d 回", games, rounds)
				}
				// 絵札を伏せる回が無いと、上の確認が空振りになる
				if withPoints == 0 {
					t.Errorf("%d ゲームのどれも伏せ札に絵札がありませんでした。シードを変えてください", games)
				}
				if reveal == "on" && revealedRounds == 0 {
					t.Errorf("表にする設定なのに、一度も絵札を表にしていません")
				}
			})
		}
	}
}

func checkRevealed(t *testing.T, g *ngame.Game, engine *nrules.Engine, reveal string) {
	t.Helper()
	shown := g.RevealedWidow()
	if reveal == "off" {
		if len(shown) != 0 {
			t.Fatalf("表にしない設定なのに %v を表にしています", shown)
		}
		return
	}
	n, err := engine.CountPoints(g.Widow())
	if err != nil {
		t.Fatal(err)
	}
	if len(shown) != n {
		t.Fatalf("伏せ札の絵札は %d 枚なのに、表にしたのは %d 枚", n, len(shown))
	}
	for _, c := range shown {
		if !cards.Contains(g.Widow(), c) {
			t.Fatalf("表にした %s が伏せ札にありません", cards.Label(c))
		}
	}
}

func checkWidowSettled(t *testing.T, g *ngame.Game, engine *nrules.Engine, rule string) {
	t.Helper()
	want := -1
	switch rule {
	case "last_trick":
		want = g.TrickWinner()
	case "napoleon":
		want = g.NapoleonSeat()
	}
	if g.WidowTaker() != want {
		t.Errorf("第 %d ゲーム: 伏せ札を取る人は %d のはずが %d", g.GameNo(), want, g.WidowTaker())
	}

	taken, err := g.TakenPoints()
	if err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, n := range taken {
		sum += n
	}
	if g.WidowTaker() < 0 {
		sum += g.WidowPoints()
	}
	if sum != g.MaxPoints() {
		t.Errorf("第 %d ゲーム: 絵札の合計が %d 枚 (伏せ札 %d 枚、取る人 %d)",
			g.GameNo(), sum, g.WidowPoints(), g.WidowTaker())
	}

	// 精算に使った枚数は、伏せ札を加えたあとのナポレオン軍の取り分と一致する
	got, err := g.NapoleonPoints()
	if err != nil {
		t.Fatal(err)
	}
	if got != g.RoundTaken() {
		t.Errorf("第 %d ゲーム: 精算は %d 枚で計算したが、ナポレオン軍の取り分は %d 枚",
			g.GameNo(), g.RoundTaken(), got)
	}
}
