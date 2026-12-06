package web

// render_test.go — 対局を最後まで進めてから、各局面の画面を実際に描いてみる。
//
// 状態機械そのものは internal/game 以下のテストが見ているので、ここでは
// 「ビューモデルへの詰め替えとテンプレートが通ること」だけを確かめる。
// 結果画面は 1 ゲーム遊びきらないと出てこないので、HTTP 越しに操作する
// テストでは届きにくい。

import (
	"bytes"
	"context"
	"math/rand"
	"strings"
	"testing"

	"hearts/internal/cards"
	dgame "hearts/internal/game/daifugo"
	ngame "hearts/internal/game/napoleon"
	drules "hearts/internal/rules/daifugo"
	nrules "hearts/internal/rules/napoleon"
	"hearts/internal/web/view"
)

// =============================================
// 大富豪
// =============================================

func TestDaifugoRendersEveryPhase(t *testing.T) {
	// カード交換や 10捨ての画面は、称号や配札次第でしか出てこない。
	// 全ての局面が揃うまで種を変えて遊び直す。
	all := []string{
		"playing", "exchange", "jack_back", "ten_discard", "seven_give",
		"round_end", "game_over",
	}
	seen := map[string]bool{}
	for seed := int64(1); seed <= 12 && !hasAll(seen, all...); seed++ {
		engine, err := drules.New("")
		if err != nil {
			t.Fatal(err)
		}
		rng := rand.New(rand.NewSource(seed))
		opts := drules.DefaultOptions()
		opts.FirstPlay = "diamond3_free" // ♦3 縛りを外して自動操作を単純にする
		opts.TenDiscard = "on"
		opts.SevenGive = "on"
		opts.JackBack = "all"
		opts.JackBackMode = "optional"
		g, err := dgame.New(engine, rng, 2, opts)
		if err != nil {
			t.Fatal(err)
		}

		for step := 0; step < 3000; step++ {
			phase := string(g.Phase())
			if !seen[phase] {
				seen[phase] = true
				renderDaifugoPage(t, g, phase)
			}
			if g.Phase() == dgame.PhaseGameOver {
				break
			}
			advanceDaifugo(t, g, engine, rng)
		}
	}

	for _, want := range all {
		if !seen[want] {
			t.Errorf("局面 %s を一度も描いていません (到達した局面: %v)", want, keys(seen))
		}
	}
}

func hasAll(seen map[string]bool, phases ...string) bool {
	for _, p := range phases {
		if !seen[p] {
			return false
		}
	}
	return true
}

func renderDaifugoPage(t *testing.T, g *dgame.Game, phase string) {
	t.Helper()
	vm, err := buildDaifugoTableVM(g, "")
	if err != nil {
		t.Fatalf("%s のビューモデルを作れません: %v", phase, err)
	}
	var buf bytes.Buffer
	if err := view.DaifugoTablePage(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("%s の描画に失敗しました: %v", phase, err)
	}
	html := buf.String()
	if !strings.Contains(html, "大富豪") {
		t.Errorf("%s の画面にゲーム名がありません", phase)
	}

	switch phase {
	case "round_end":
		if !strings.Contains(html, "ゲームの結果") {
			t.Errorf("結果画面になっていません")
		}
		// 称号が日本語で出ていること
		if !strings.Contains(html, "大富豪") || !strings.Contains(html, "大貧民") {
			t.Errorf("称号が出ていません")
		}
		if len(vm.Ranking) != g.Players() {
			t.Errorf("順位表が %d 行しかありません", len(vm.Ranking))
		}
	case "game_over":
		if !strings.Contains(html, "勝ちです") {
			t.Errorf("最終結果になっていません")
		}
	case "exchange":
		if !strings.Contains(html, "渡すカードを") {
			t.Errorf("交換画面になっていません")
		}
	case "jack_back":
		if !strings.Contains(html, "Jバックを使いますか") {
			t.Errorf("Jバックの選択画面になっていません")
		}
		if len(vm.JackBackCards) == 0 {
			t.Errorf("出した手が画面に出ていません")
		}
	case "ten_discard":
		if !strings.Contains(html, "10捨て") || !strings.Contains(html, "捨てるカードを") {
			t.Errorf("10捨ての画面になっていません")
		}
		if vm.HandOverNeed <= 0 {
			t.Errorf("捨てる枚数が %d です", vm.HandOverNeed)
		}
	case "seven_give":
		if !strings.Contains(html, "7渡し") || !strings.Contains(html, "渡すカードを") {
			t.Errorf("7渡しの画面になっていません")
		}
		if vm.HandOverToName == "" {
			t.Errorf("渡す相手が出ていません")
		}
	}
}

// advanceDaifugo は人間の席を 1 手だけランダムに進める。
func advanceDaifugo(t *testing.T, g *dgame.Game, engine *drules.Engine, rng *rand.Rand) {
	t.Helper()
	switch g.Phase() {
	case dgame.PhaseRoundEnd:
		if err := g.Next(); err != nil {
			t.Fatal(err)
		}
	case dgame.PhaseExchange:
		if err := g.SubmitExchange(firstNumbers(g.ExchangeNeed())); err != nil {
			t.Fatal(err)
		}
	case dgame.PhaseJackBack:
		if err := g.SubmitJackBack(true); err != nil {
			t.Fatal(err)
		}
	case dgame.PhaseTenDiscard:
		if err := g.SubmitTenDiscard(firstNumbers(g.HandOverNeed())); err != nil {
			t.Fatal(err)
		}
	case dgame.PhaseSevenGive:
		if err := g.SubmitSevenGive(firstNumbers(g.HandOverNeed())); err != nil {
			t.Fatal(err)
		}
	case dgame.PhasePlaying:
		plays, err := engine.LegalPlays(g.Hand(), g.Field(), g.Reversed())
		if err != nil {
			t.Fatal(err)
		}
		if len(plays) == 0 {
			if err := g.Pass(); err != nil {
				t.Fatal(err)
			}
			return
		}
		play := plays[rng.Intn(len(plays))]
		hand := g.Hand()
		nums := make([]int, 0, len(play))
		used := map[int]bool{}
		for _, c := range play {
			for i, h := range hand {
				if h == c && !used[i] {
					used[i] = true
					nums = append(nums, i+1)
					break
				}
			}
		}
		if err := g.PlayCards(nums); err != nil {
			t.Fatal(err)
		}
	}
}

// =============================================
// ナポレオン
// =============================================

func TestNapoleonRendersEveryPhase(t *testing.T) {
	engine, err := nrules.New("")
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(4))
	g, err := ngame.New(engine, rng, 2, nrules.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	for step := 0; step < 3000; step++ {
		phase := string(g.Phase())
		if !seen[phase] {
			seen[phase] = true
			renderNapoleonPage(t, g, phase)
		}
		if g.Phase() == ngame.PhaseGameOver {
			break
		}
		advanceNapoleon(t, g, rng)
	}

	for _, want := range []string{"playing", "trick_done", "round_done", "game_over"} {
		if !seen[want] {
			t.Errorf("局面 %s を一度も描いていません (到達した局面: %v)", want, keys(seen))
		}
	}
}

func renderNapoleonPage(t *testing.T, g *ngame.Game, phase string) {
	t.Helper()
	vm, err := buildNapoleonTableVM(g, "")
	if err != nil {
		t.Fatalf("%s のビューモデルを作れません: %v", phase, err)
	}
	var buf bytes.Buffer
	if err := view.NapoleonTablePage(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("%s の描画に失敗しました: %v", phase, err)
	}
	html := buf.String()

	switch phase {
	case "bidding":
		if !strings.Contains(html, "ナポレオン宣言") {
			t.Errorf("競りの画面になっていません")
		}
	case "playing":
		// 指名したカードと、取った絵札の枚数はプレイ中ずっと見えている
		if vm.AideCardLabel == "" {
			t.Errorf("指名したカードがビューモデルに入っていません")
		}
		if !strings.Contains(html, "副官指名") {
			t.Errorf("副官の指名カードが画面に出ていません")
		}
		if !strings.Contains(html, "絵札") {
			t.Errorf("取った絵札の枚数が画面に出ていません")
		}
	case "round_done":
		if !strings.Contains(html, "ゲームの結果") {
			t.Errorf("精算の画面になっていません")
		}
		if !strings.Contains(html, "ナポレオン軍の勝ち") && !strings.Contains(html, "連合軍の勝ち") {
			t.Errorf("勝敗が出ていません")
		}
		// 精算では副官が明かされる
		if !g.Solo() && vm.AideName == "" {
			t.Errorf("副官が明かされていません")
		}
	case "game_over":
		if !strings.Contains(html, "勝ちです") {
			t.Errorf("最終結果になっていません")
		}
	}
}

func advanceNapoleon(t *testing.T, g *ngame.Game, rng *rand.Rand) {
	t.Helper()
	switch g.Phase() {
	case ngame.PhaseBidding:
		// 人間は必ずパスする。CPU だけで競りが決まる。
		if err := g.SubmitBid(0, "", true); err != nil {
			t.Fatal(err)
		}
	case ngame.PhaseNaming:
		choices := g.AideChoices()
		c := choices[rng.Intn(len(choices))]
		if err := g.SubmitAide(c.Suit, c.Rank); err != nil {
			t.Fatal(err)
		}
	case ngame.PhaseDiscarding:
		nums := make([]int, 0, g.WidowSize())
		for i := 1; i <= g.WidowSize(); i++ {
			nums = append(nums, i)
		}
		if err := g.SubmitDiscard(nums); err != nil {
			t.Fatal(err)
		}
	case ngame.PhasePlaying:
		legal, err := g.LegalCards()
		if err != nil {
			t.Fatal(err)
		}
		pick := legal[rng.Intn(len(legal))]
		n := cards.IndexOf(g.Hand(), pick)
		if err := g.PlayCard(n + 1); err != nil {
			t.Fatal(err)
		}
	case ngame.PhaseTrickDone, ngame.PhaseRoundDone:
		if err := g.Next(); err != nil {
			t.Fatal(err)
		}
	}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// firstNumbers は手札の先頭から n 枚ぶんの表示番号。
func firstNumbers(n int) []int {
	out := make([]int, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, i)
	}
	return out
}

// 伏せ直した埋め札: 表にした絵札はトリック中に出し、精算では伏せ札の全部と
// 取った人を出す。
func TestNapoleonRendersWidow(t *testing.T) {
	engine, err := nrules.New("")
	if err != nil {
		t.Fatal(err)
	}
	o := nrules.DefaultOptions()
	o.WidowRule = "napoleon"
	o.WidowReveal = "on"
	rng := rand.New(rand.NewSource(31))
	g, err := ngame.New(engine, rng, 8, o)
	if err != nil {
		t.Fatal(err)
	}

	sawShown, sawResult := false, false
	for step := 0; step < 20000 && g.Phase() != ngame.PhaseGameOver; step++ {
		switch g.Phase() {
		case ngame.PhasePlaying, ngame.PhaseRoundDone:
			vm, err := buildNapoleonTableVM(g, "")
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			if err := view.NapoleonTablePage(vm).Render(context.Background(), &buf); err != nil {
				t.Fatal(err)
			}
			html := buf.String()
			if g.Phase() == ngame.PhasePlaying {
				// 交換後カードはトリック中ずっと場に出ている。人間はナポレオンに
				// ならないので、表にした絵札だけが表向き、残りは裏向き。
				checkWidowPile(t, html, g.WidowSize(), len(g.RevealedWidow()), 0)
				sawShown = sawShown || len(g.RevealedWidow()) > 0
			} else {
				if !strings.Contains(html, `id="widow-result"`) {
					t.Fatalf("精算に伏せ直した札が出ていません")
				}
				want := g.Names()[g.NapoleonSeat()] + " が取りました"
				if !strings.Contains(html, want) {
					t.Fatalf("精算に「%s」が出ていません", want)
				}
				sawResult = true
			}
		}
		advanceNapoleon(t, g, rng)
	}
	if !sawShown {
		t.Error("表にした伏せ札を一度も描いていません")
	}
	if !sawResult {
		t.Error("精算を一度も描いていません")
	}
}

// checkWidowPile は盤面の交換後カードの枚数を、見せ方ごとに確かめる。
func checkWidowPile(t *testing.T, html string, total, public, own int) {
	t.Helper()
	if !strings.Contains(html, `id="widow-pile"`) {
		t.Fatalf("トリック中なのに伏せ札のミニ表示がありません")
	}
	got := map[string]int{
		view.WidowPublic: strings.Count(html, `data-widow-card="`+view.WidowPublic+`"`),
		view.WidowHidden: strings.Count(html, `data-widow-card="`+view.WidowHidden+`"`),
		view.WidowOwn:    strings.Count(html, `data-widow-card="`+view.WidowOwn+`"`),
	}
	want := map[string]int{
		view.WidowPublic: public,
		view.WidowHidden: total - public - own,
		view.WidowOwn:    own,
	}
	for k, w := range want {
		if got[k] != w {
			t.Fatalf("交換後カードの %s が %d 枚のはずが %d 枚 (全体 %v)", k, w, got[k], got)
		}
	}
	if n := strings.Count(html, `title="あなたにだけ見えています"`); n != own {
		t.Fatalf("ナポレオン本人向けのツールチップが %d 個のはずが %d 個", own, n)
	}
	// ミニ表示は上部の情報行にあり、円卓より前に出る
	if i, j := strings.Index(html, `id="widow-pile"`), strings.Index(html, "grid-rows-3"); j >= 0 && i > j {
		t.Fatalf("伏せ札が円卓より後ろ (下) に出ています")
	}
}

// 人間がナポレオンなら、自分で伏せた札は表向き (自分にだけ見える) で場に出る。
// 表にする設定の絵札は、ほかの人にも見える札として区別する。
func TestNapoleonWidowPileForHumanNapoleon(t *testing.T) {
	for _, reveal := range []string{"off", "on"} {
		t.Run(reveal, func(t *testing.T) {
			engine, err := nrules.New("")
			if err != nil {
				t.Fatal(err)
			}
			o := nrules.DefaultOptions()
			o.WidowReveal = reveal
			rng := rand.New(rand.NewSource(7))
			g, err := ngame.New(engine, rng, 1, o)
			if err != nil {
				t.Fatal(err)
			}

			// 人間の番が来たら最も強い宣言をして、必ずナポレオンになる
			for step := 0; step < 200 && g.Phase() == ngame.PhaseBidding; step++ {
				bids, err := g.AvailableBids()
				if err != nil {
					t.Fatal(err)
				}
				if len(bids) == 0 {
					t.Fatal("宣言の候補がありません")
				}
				b := bids[len(bids)-1]
				if err := g.SubmitBid(b.Count, b.Suit, false); err != nil {
					t.Fatal(err)
				}
			}
			if g.NapoleonSeat() != ngame.HumanSeat {
				t.Fatalf("人間がナポレオンになっていません (席 %d)", g.NapoleonSeat())
			}
			if err := g.SubmitAide(g.AideChoices()[0].Suit, g.AideChoices()[0].Rank); err != nil {
				t.Fatal(err)
			}
			// 絵札が交換後カードに入るよう、手札の右端 (A 側) から伏せる
			hand := g.Hand()
			nums := make([]int, 0, g.WidowSize())
			for i := 0; i < g.WidowSize(); i++ {
				nums = append(nums, len(hand)-i)
			}
			if err := g.SubmitDiscard(nums); err != nil {
				t.Fatal(err)
			}
			if g.Phase() != ngame.PhasePlaying {
				t.Fatalf("トリックに入っていません: %s", g.Phase())
			}

			vm, err := buildNapoleonTableVM(g, "")
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			if err := view.NapoleonTablePage(vm).Render(context.Background(), &buf); err != nil {
				t.Fatal(err)
			}
			public := len(g.RevealedWidow())
			if reveal == "on" && public == 0 {
				t.Fatalf("A 側から伏せたのに表にする絵札がありません: %v", g.Widow())
			}
			checkWidowPile(t, buf.String(), g.WidowSize(), public, g.WidowSize()-public)
		})
	}
}

// 伏せ直すときの注意書きは、伏せ札の行き先と表にするかどうかで変わる。
func TestNapoleonWidowNote(t *testing.T) {
	for _, tc := range []struct {
		rule, reveal string
		want, avoid  string
	}{
		{"none", "off", "誰も取れない", "表にして"},
		{"last_trick", "off", "最終トリックの勝者", "表にして"},
		{"napoleon", "on", "得点は減りません", "誰も取れない"},
	} {
		o := nrules.DefaultOptions()
		o.WidowRule, o.WidowReveal = tc.rule, tc.reveal
		note := napoleonWidowNote(o)
		if !strings.Contains(note, tc.want) || strings.Contains(note, tc.avoid) {
			t.Errorf("%s/%s の注意書きが想定と違います: %s", tc.rule, tc.reveal, note)
		}
		if tc.reveal == "on" && !strings.Contains(note, "表にして") {
			t.Errorf("%s/%s: 表にする旨がありません: %s", tc.rule, tc.reveal, note)
		}
	}
}
