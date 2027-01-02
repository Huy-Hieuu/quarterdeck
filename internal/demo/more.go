package demo

import (
	"embed"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/plan"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// The cards of the demo are files as a first mate writes them.
//
//go:embed cards
var files embed.FS

func cards(lang string) map[string]card.Card {
	out := map[string]card.Card{}
	list, err := fs.Glob(files, "cards/*."+lang+".json")
	if err != nil {
		panic(err)
	}
	for _, name := range list {
		b, err := files.ReadFile(name)
		if err != nil {
			panic(err)
		}
		c, picture, err := card.Parse(b)
		if err != nil || picture != nil {
			panic("demo: bad card " + path.Base(name))
		}
		out[c.ID] = c
	}
	return out
}

// past makes twelve hours of an account from what each half hour took.
func past(left int, scale float64, use string) []int {
	out := make([]int, 72)
	v := float64(left)
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = min(int(v+.5), 100)
		v += float64(use[i/3]-'0') / 3 * scale
	}
	return out
}

// upcoming are the invented dates and the work file, in the language of the
// view like the cards.
func upcoming(now time.Time, lang string, asking bool) *model.Plan {
	in := func(en, vi string) string {
		if lang == "vi" {
			return vi
		}
		return en
	}
	at := func(days, h, m int) int64 {
		return time.Date(now.Year(), now.Month(), now.Day()+days, h, m, 0, 0, now.Location()).Unix()
	}
	// The call is always a few hours away, so that no hour of the day hides it.
	call := now.Add(5*time.Hour + 20*time.Minute).Truncate(30 * time.Minute)
	raw := in("call Mia ", "gọi Mia ") + call.Format("15:04")
	p := &model.Plan{File: true, Checked: now.Add(-2 * time.Minute).Unix(), Dates: []model.Date{
		{ID: "w-call", When: call.Unix(), Timed: true, Title: in("Call Mia about the contract", "Gọi Mia về hợp đồng"), Who: "Mia", Prep: in("read the draft again", "đọc lại bản nháp"), From: "you", Yours: true, Raw: raw},
		{ID: "w-price", When: at(1, 21, 0), Timed: true, Title: in("Agree on the winter prices", "Thống nhất bảng giá mùa đông"), Who: "Dana", From: "you", Yours: true},
		{ID: "w-beta", When: at(4, 0, 0), Title: in("Last day for the beta in the store", "Hạn nộp bản beta lên store"), From: "agent", Tentative: true},
		{ID: "w-launch", When: at(4, 9, 30), Timed: true, Title: in("Launch meeting for the beta", "Họp ra mắt bản beta"), Who: in("mobile team", "nhóm mobile"), From: "agent"},
		{ID: "w-domain", When: at(6, 0, 0), Title: in("Renew the domain of the shop", "Gia hạn tên miền của shop"), From: "you", Yours: true},
	}}
	// What was ticked off, and when: the page of dates shows it on its day.
	p.Closed = []model.Date{
		{ID: "w-invoice", When: at(-2, 0, 0), Title: in("Send the invoice to the baker", "Gửi hóa đơn cho tiệm bánh"), From: "you", Yours: true, Done: at(-2, 16, 40)},
		{ID: "w-dana", When: at(-1, 10, 0), Timed: true, Title: in("Call Dana about the cake photos", "Gọi Dana về ảnh bánh"), Who: "Dana", From: "you", Yours: true, Done: at(-1, 10, 25)},
	}
	// The person's own calendar, as a calendar command would print it.
	home, office := in("Home", "Nhà"), in("Work", "Công việc")
	p.Events = []model.Event{
		{Title: in("Winter market", "Chợ mùa đông"), Start: at(-1, 0, 0), End: at(1, 0, 0), AllDay: true, Calendar: home},
		{Title: in("Breakfast with the team", "Ăn sáng với nhóm"), Start: at(0, 8, 0), End: at(0, 9, 0), Calendar: office},
		{Title: in("Dentist", "Khám răng"), Start: at(1, 15, 30), End: at(1, 16, 15), Calendar: home},
		{Title: in("Lunch with Ana", "Ăn trưa với Ana"), Start: at(3, 12, 0), End: at(3, 13, 30), Calendar: home},
		{Title: in("Shop planning for January", "Lên kế hoạch tháng 1 cho shop"), Start: at(5, 9, 0), End: at(5, 11, 0), Calendar: office},
		{Title: in("New Year's dinner", "Tiệc tất niên"), Start: at(7, 19, 0), End: at(7, 22, 0), Calendar: home},
		{Title: in("Trip to the coast", "Đi biển"), Start: at(15, 0, 0), End: at(17, 0, 0), AllDay: true, Calendar: home},
	}
	from, to := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, now.Location()), time.Date(now.Year(), now.Month()+4, 1, 0, 0, 0, 0, now.Location())
	p.Read = &model.Span{From: from.Unix(), To: to.Unix()}
	proof := func(s string) *words.Link {
		l, _ := words.SafeLink("https://git.example.com/" + s)
		return &l
	}
	beta, shop, copies := in("Store beta", "Bản beta"), in("Shop", "Cửa hàng"), in("Backups", "Sao lưu")
	ago := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	p.Work = []model.Job{
		{Title: in("Release notes", "Ghi chú phát hành"), Group: beta, State: "running", Act: in("testers read what is new", "người thử biết bản này có gì mới")},
		{Title: in("Order search", "Tìm kiếm đơn"), Group: shop, State: "running", Act: in("find an old order in one second", "tìm ra một đơn cũ trong một giây")},
		{Title: in("Check the screenshots", "Duyệt ảnh chụp màn hình"), Group: beta, State: "others", Waits: "Mia", At: at(-2, 9, 0)},
		{Title: in("New product photos", "Ảnh sản phẩm mới"), Group: shop, State: "others", Waits: in("the client", "khách"), At: at(-3, 9, 0), When: at(-1, 0, 0), Due: at(0, 0, 0) - 1},
		{Title: in("Switch off the old backup storage", "Tắt kho sao lưu cũ"), Group: copies, State: "planned", When: at(12, 0, 0), Due: at(13, 0, 0) - 1, Waits: in("a full week on the new one", "kho mới chạy đủ một tuần")},
		{Title: in("Invite 20 beta testers", "Mời 20 người thử bản beta"), Group: beta, State: "planned"},
		{Title: in("New checkout page", "Trang thanh toán mới"), Group: shop, State: "done", At: ago(90 * time.Minute), Proof: proof("shop/pull/204")},
		{Title: in("Trial restore from the new storage", "Khôi phục thử từ kho mới"), Group: copies, State: "done", At: at(-1, 15, 0), Proof: proof("data/pull/88")},
		{Title: in("Fix the login", "Sửa lỗi đăng nhập"), Group: beta, State: "done", At: at(-2, 11, 0), Proof: proof("mobile/pull/412")},
	}
	if asking { // two answers that nobody read
		for i, j := range []model.Job{
			{Mine: in("Does the new checkout work on an old phone?", "Trang thanh toán mới có chạy trên máy cũ không?"), Says: []string{
				in("Yes. Tested on three phones from 2021.", "Có. Đã thử trên ba máy đời 2021."), in("The slowest one needs 2 seconds for the page.", "Máy chậm nhất mở trang mất 2 giây.")}},
			{Mine: in("Can we really restore from the new storage?", "Khôi phục từ kho mới có thật sự được không?"), Says: []string{
				in("Yes, one full restore took 40 minutes.", "Được, khôi phục trọn bộ mất 40 phút."), in("All 1,204 files were the same.", "Đủ 1.204 tệp, không tệp nào khác.")}},
		} {
			x := &p.Work[6+i]
			x.Mine, x.Says, x.Unread = j.Mine, j.Says, true
		}
		x := &p.Work[7] // and one has a story
		x.Stand, x.Next = in("the new storage runs beside the old one", "kho mới chạy song song với kho cũ"), in("switch off the old one", "tắt kho cũ")
		x.Past = []model.Past{
			{At: at(-3, 10, 0), Text: in("The new storage is ready.", "Kho mới đã sẵn sàng.")},
			{At: at(-2, 9, 30), Text: in("The first restore stopped after 10 minutes.", "Lần khôi phục đầu dừng sau 10 phút.")},
			{At: at(-1, 14, 10), Text: in("Second try with a larger disk.", "Thử lần hai với ổ đĩa lớn hơn.")}}
	}
	if !asking { // the calm day: what was decided is done
		p.Work = append(p.Work, model.Job{Title: in("Move the backups", "Chuyển bản sao lưu"), Group: copies, State: "done", At: ago(50 * time.Minute), Proof: proof("data/pull/91")})
	} else { // what waits for the person beside the cards: one names its card, one has its own choices
		end := func(tone, en, vi string) *card.End { return &card.End{Text: in(en, vi), Tone: tone} }
		p.Work = append(p.Work,
			model.Job{Title: in("Choose the backup storage", "Chọn kho sao lưu"), Group: copies, State: "you", Card: "data/move-backups"},
			model.Job{Title: in("Which photo opens the shop page?", "Chọn ảnh mở đầu trang cửa hàng?"), Group: "Corner Shop", State: "you", At: ago(310 * time.Minute), Own: &card.Card{
				Why: in("The page is ready. Only its first photo is missing.", "Trang đã xong, chỉ còn thiếu ảnh đầu trang."),
				Options: []card.Option{
					{Label: in("The bread", "Ổ bánh mì"), Why: in("It is there already and loads fast.", "Có sẵn và tải nhanh."), Reply: "bread", Recommended: true, Flow: []string{in("Use the photo", "Dùng ảnh có sẵn"), in("Page goes online", "Đưa trang lên")}, End: end("good", "Online today", "Lên ngay hôm nay")},
					{Label: in("The bakers", "Hai người thợ"), Why: in("Warmer, but it needs a new photo.", "Ấm hơn, nhưng phải chụp mới."), Reply: "bakers", Flow: []string{in("Take the photo", "Chụp ảnh mới"), in("Cut and light it", "Cắt và chỉnh sáng"), in("Page goes online", "Đưa trang lên")}, End: end("warn", "Two days later", "Chậm hai ngày")},
				}}},
			model.Job{Title: in("Send Mia the signed contract", "Gửi Mia hợp đồng đã ký"), Group: "Corner Shop", State: "you", Act: in("sign page 3 and send it back", "ký trang 3 rồi gửi lại"), At: ago(26 * time.Hour), When: at(2, 17, 0), Due: at(2, 17, 0), Proof: proof("offers/contract")})
	}
	plan.Sort(p.Dates)
	return p
}

// said are the prepared answers in the language of the cards.
func (f *Fleet) known(id string) []qa {
	if strings.HasPrefix(f.cfg.Lang, "vi") {
		return cannedVi[short(id)]
	}
	return canned[short(id)]
}

var cannedVi = map[string][]qa{
	"offer-dana": {
		{"Giá đã gồm gì?", "Thiết kế, trang đặt bánh và một tháng sửa lỗi. Chưa gồm tiền tên miền.", "bản báo giá"},
		{"Dana cần trước ngày nào?", "Trước cuối tuần. Chị ấy họp với hai tiệm còn lại vào Chủ nhật.", "thư của Dana"},
	},
	"move-backups": {
		{"Có rủi ro gì?", "Rủi ro thấp. Kho cũ vẫn chạy cho đến khi kho mới có đủ một tuần bản sao.", "kế hoạch chuyển kho"},
		{"Hoàn tác thế nào?", "Tắt một công tắc. Kho cũ còn giữ mọi bản sao của 30 ngày gần nhất.", "kế hoạch chuyển kho"},
	},
	"order-search": {
		{"Nếu có lỗi thì sao?", "Bật lại tìm kiếm cũ bằng một công tắc. Không đơn nào bị đổi.", "ghi chú của shop-api"},
	},
	"store-beta": {
		{"Mất bao lâu?", "Khoảng mười phút của bạn, rồi store duyệt trong một ngày.", "hướng dẫn phát hành"},
	},
	"old-databases": {
		{"Trong đó có gì?", "Đơn hàng thử của ba dự án đã xong từ mùa xuân. Không có dữ liệu khách.", "danh sách"},
		{"Khôi phục được không?", "Được, trong một tháng. Bản sao cuối nằm trong kho sao lưu.", "danh sách"},
	},
}
