package deck

import (
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// A question of a matter is a decision like any other, with nothing in it that
// its writer did not say.
func TestAQuestionOfAMatterIsADecision(t *testing.T) {
	s := &model.Snapshot{
		Asks: []model.Ask{ask("card", func(a *model.Ask) { a.Question = "On a card already?" })},
		Matters: []model.Matter{{ID: "corner/shop", Title: "Corner Shop", Items: []model.Item{
			{ID: "plan", Kind: model.ItemYou, Text: "Which plan? All of the words.", Due: "today", Ask: &model.Question{Kind: model.AskChoose, Q: "Which plan?", Undo: model.UndoNo, Risk: "it is paid",
				Because: "Enough for a year.", Options: []model.Choice{{Label: "Middle", Then: "$45", Reply: "the middle plan", Recommended: true}, {Label: "Small", Reply: "the small plan"}}}},
			{ID: "raw", Kind: model.ItemYou, Text: `Change the print shop? The old one is late. To agree, reply "change it".`},
			{ID: "sign", Kind: model.ItemYou, Text: "Sign page 3 and send it", Do: "Sign page 3"},
			{ID: "twice", Kind: model.ItemYou, Text: "On a card already?"},
			{ID: "over", Kind: model.ItemYou, Text: "Is it over?", Done: true},
			{ID: "said", Kind: model.ItemSaid, Text: "Is it here?"},
		}}},
	}
	Questions(s, "first mate")
	if got := ids(s.Asks); got != ids([]model.Ask{{ID: "card"}, {ID: "matter/corner-shop/plan"}, {ID: "matter/corner-shop/raw"}}) {
		t.Fatalf("the decisions are %s", got)
	}
	plan, raw := &s.Asks[1], &s.Asks[2]
	if plan.Question != "Which plan?" || plan.By != "today" || plan.Agent != "first mate" || !plan.Final() || plan.Undoing(8) != 24 || Raw(plan) ||
		len(plan.Options) != 2 || !plan.Options[0].Rec || plan.Options[0].Reply != "the middle plan" || plan.Context.Because != "Enough for a year." {
		t.Errorf("the question with its parts: %+v", plan)
	}
	if !Raw(raw) || raw.Question != "Change the print shop?" || raw.What != `The old one is late. To agree, reply "change it".` || raw.Undoing(8) != 8 ||
		len(raw.Options) != 1 || raw.Options[0].Reply != "change it" || raw.Options[0].Rec || raw.Context.Because != "" {
		t.Errorf("the one in plain words: %+v", raw)
	}
	rev := plan.Rev
	s.Asks = s.Asks[:1]
	s.Matters[0].Items[0].Ask.Options[1].Reply = "no plan at all"
	Questions(s, "first mate")
	if s.Asks[1].Rev == rev {
		t.Error("an answer that means something else has the old revision")
	}
	s.Matters[0].Items[0].Done = true // ticked off
	Settle(s)
	if s.Asks[1].Fold != "closed" || s.Asks[2].Fold == "closed" || s.Asks[0].Fold == "closed" {
		t.Errorf("after the tick: %q %q %q", s.Asks[0].Fold, s.Asks[1].Fold, s.Asks[2].Fold)
	}
}

// The first words of an old line are its question, and a reply is offered only
// when the line names exactly one.
func TestPlainWordsAreNotGuessed(t *testing.T) {
	for _, c := range []struct{ text, head, rest, say string }{
		{"Đổi nhà in không? Nhắn \"đổi nhà in\" là được.", "Đổi nhà in không?", "Nhắn \"đổi nhà in\" là được.", "đổi nhà in"},
		{"Bảng giá mới đang chờ: A giữ giá, B tăng.", "Bảng giá mới đang chờ", "A giữ giá, B tăng.", ""},
		{`Close it now? Reply "yes" or "no".`, "Close it now?", `Reply "yes" or "no".`, ""},
		{`Close it now? Reply "yes". To wait, reply "wait".`, "Close it now?", `Reply "yes". To wait, reply "wait".`, ""},
		{"See https://example.com/?a=b for the offer", "See https://example.com/?a=b for the offer", "", ""},
		{"No. 5 is late", "No. 5 is late", "", ""},
		{"", "", "", ""},
	} {
		head, rest := clause(c.text)
		if say := toSay(c.text); head != c.head || rest != c.rest || say != c.say {
			t.Errorf("%q: %q, %q, %q", c.text, head, rest, say)
		}
	}
}
