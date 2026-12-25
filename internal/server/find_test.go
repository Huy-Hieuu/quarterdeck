package server

import (
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

func TestFindNeedsEveryWordWithoutAccents(t *testing.T) {
	s := &model.Snapshot{Asks: []model.Ask{{ID: "a", Question: "Chuyển kho?", Since: 5}},
		Plan: &model.Plan{Work: []model.Job{
			{Title: "Backups", Round: 9, Past: []model.Past{{At: 1, Text: "Khôi phục thử đã chạy"}, {At: 2, Text: "Giá mới"}}},
			{Title: "Prices", Round: 8, Says: []string{"khôi"}}}}}
	got := find(s, map[string]model.Answer{"gone": {Ask: "Khôi phục ngay?", Text: "Có", At: 3}}, "khoi  PHUC")
	if len(got) != 2 || got[0].Title != "Backups" || got[0].Lines[got[0].Line] != "Khôi phục thử đã chạy" || got[1].Title != "Khôi phục ngay?" {
		t.Fatalf("found %+v", got)
	}
	if got := find(s, nil, "  "); len(got) != 0 {
		t.Fatalf("no words find %+v", got)
	}
}
