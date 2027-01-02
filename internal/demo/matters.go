package demo

import (
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// matters are the invented lines of talk: two clients that moved while the
// person was away, three that wait, and a few that are quiet.
func matters(now time.Time, lang string, calm bool) []model.Matter {
	in := func(en, vi string) string {
		if lang == "vi" {
			return vi
		}
		return en
	}
	ago := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	const m, h, day = time.Minute, time.Hour, 24 * time.Hour
	clients, own := in("Clients", "Khách hàng"), in("Own work", "Việc riêng")
	you := in("you", "bạn")
	num := func(n float64) *float64 { return &n }

	dana := model.Matter{ID: "dana", Title: "Dana Cakes", Group: clients, With: "Dana", Match: []string{"Dana Cakes"},
		Now:  in("Dana chose six cake photos for the order page. The opening hours of her third shop are still missing.", "Dana đã chọn sáu ảnh bánh cho trang đặt bánh. Còn thiếu giờ mở cửa của tiệm thứ ba."),
		Next: in("Send the answer about the photos, then ask for the hours of the third shop.", "Gửi câu trả lời về ảnh, rồi hỏi giờ mở cửa của tiệm thứ ba."),
		Items: []model.Item{
			{ID: "d-said-3", Kind: model.ItemSaid, Who: "Dana", At: ago(8 * m), Text: in("“The lemon cake goes first, it is the one people ask for.”", "“Bánh chanh đứng đầu nhé, khách hỏi nó nhiều nhất.”")},
			{ID: "d-sent-2", Kind: model.ItemSent, Who: you, Mine: true, At: ago(20 * m), Text: in("Asked which photo comes first on the order page", "Hỏi ảnh nào đứng đầu trang đặt bánh"),
				Body: in("Hi Dana, the six photos are on the page now.\n\nOne of them is the first thing people see. I would take the lemon cake or the walnut cake.\n\nWhich one do you want at the top?",
					"Chào Dana, sáu tấm ảnh đã ở trên trang.\n\nMột tấm là thứ đầu tiên khách nhìn thấy. Tôi sẽ chọn bánh chanh hoặc bánh óc chó.\n\nChị muốn tấm nào ở trên cùng?")},
			{ID: "d-said-1", Kind: model.ItemSaid, Who: "Dana", At: ago(33 * m), Text: in("“Here are the six photos. The walnut cake is new this winter.”", "“Đây là sáu tấm ảnh. Bánh óc chó là món mới mùa đông này.”")},
			{ID: "d-draft", Kind: model.ItemDraft, At: ago(6 * m), Text: in("Answer to Dana about the photos", "Câu trả lời Dana về ảnh"),
				Body: in("Thank you, Dana. The lemon cake is at the top now.\n\nThe other five follow in the order you sent them, and each one has its name under the photo.\n\nOne thing is still missing: when is the shop by the river open on Sundays?",
					"Cảm ơn Dana. Bánh chanh đã đứng đầu trang.\n\nNăm bánh còn lại theo đúng thứ tự chị gửi, tên bánh nằm ngay dưới mỗi ảnh.\n\nCòn thiếu một điều: tiệm bên sông mở cửa giờ nào vào Chủ nhật?"),
				Ask: &model.Question{Kind: model.AskSend, Q: in("Send Dana the answer about the photos?", "Gửi Dana câu trả lời về ảnh?"), To: in("Dana, by email", "Dana, qua email"),
					Options: []model.Choice{
						{Label: in("Send it", "Gửi"), Then: in("Dana has it in a minute", "Dana nhận được ngay"), Reply: in("send the answer about the photos", "gửi câu trả lời về ảnh"), Recommended: true},
						{Label: in("Change it first", "Sửa trước"), Then: in("nothing is sent yet", "chưa gửi gì"), Reply: in("do not send the answer about the photos, I change it first", "chưa gửi câu trả lời về ảnh, tôi sửa trước")}},
					Because: in("Dana asked this morning. She waits only for this answer.", "Dana hỏi từ sáng. Chị ấy chỉ còn chờ câu này."),
					Undo:    model.UndoNo, Risk: in("nobody can recall a sent message", "thư đã gửi thì không rút lại được")}},
			{ID: "d-dec-1", Kind: model.ItemDecided, At: ago(41 * m), Text: in("The order page shows six cakes, not the whole list.", "Trang đặt bánh chỉ hiện sáu loại bánh, không phải cả danh sách.")},
			{ID: "d-dec-2", Kind: model.ItemDecided, At: ago(7 * m), Text: in("The lemon cake is the first photo.", "Bánh chanh là ảnh đầu trang.")},
			{ID: "d-wait-1", Kind: model.ItemOthers, Who: "Dana", At: ago(2 * day), Text: in("sends the opening hours of the shop by the river", "gửi giờ mở cửa của tiệm bên sông")},
			{ID: "d-wait-2", Kind: model.ItemOthers, Who: "Dana", At: ago(49 * m), Text: in("takes a new photo of the walnut cake in daylight", "chụp lại ảnh bánh óc chó dưới ánh sáng ngày")},
			{ID: "d-date", Kind: model.ItemDate, At: ago(50 * m), Due: in("Thursday", "Thứ Năm"), Text: in("Dana's winter cakes go on sale", "bánh mùa đông của Dana bắt đầu bán")},
			{ID: "d-link", Kind: model.ItemLink, At: ago(3 * h), URL: "https://git.example.com/dana/pull/41", Text: in("the order page as Dana saw it", "trang đặt bánh như Dana đã xem")},
			{ID: "d-old", Kind: model.ItemYou, Done: true, At: ago(26 * h), Text: in("Choose the colours of the order page", "Chọn màu cho trang đặt bánh")},
		}}
	dana.At, dana.Seen = ago(6*m), ago(45*m)

	shop := model.Matter{ID: "shop", Title: "Corner Shop", Group: clients, With: "Mia", Match: []string{"Corner Shop"},
		Now:  in("After Mia signs the contract, she sends it back. The shop page waits for its first photo.", "Khi ký xong hợp đồng, Mia sẽ gửi lại. Trang cửa hàng còn chờ ảnh đầu trang."),
		Next: in("Choose the photo. Then the page can go online.", "Hãy chọn ảnh. Sau đó trang mới lên mạng được."),
		Items: []model.Item{
			{ID: "s-said-1", Kind: model.ItemSaid, Who: "Mia", At: ago(130 * m), Text: in("“I send the contract back as soon as it is signed.”", "“Ký xong tôi gửi lại hợp đồng ngay.”")},
			{ID: "s-sent-1", Kind: model.ItemSent, Who: you, Mine: true, At: ago(3 * h), Text: in("Sent Mia the contract, page 3 is hers to sign", "Gửi Mia hợp đồng, trang 3 để chị ký")},
			{ID: "s-wait-1", Kind: model.ItemOthers, Who: "Mia", At: ago(58 * m), Text: in("names the products of nine photos", "ghi tên sản phẩm cho chín tấm ảnh")},
			{ID: "s-dec-1", Kind: model.ItemDecided, At: ago(28 * h), Text: in("The shop page starts with the old checkout.", "Trang cửa hàng ra mắt với trang thanh toán cũ.")},
			{ID: "s-search", Kind: model.ItemYou, At: ago(5 * h), Text: in("Which plan for the search? The small one is slow above 2,000 orders a day.", "Chọn gói nào cho máy tìm kiếm? Gói nhỏ chậm khi quá 2.000 đơn mỗi ngày."),
				Ask: &model.Question{Kind: model.AskChoose, Q: in("Which plan for the search?", "Chọn gói nào cho máy tìm kiếm?"),
					Options: []model.Choice{
						{Label: in("Middle plan", "Gói vừa"), Then: in("$45 a month", "45 $ mỗi tháng"), Reply: in("the middle plan for the search", "máy tìm kiếm: gói vừa"), Recommended: true, Value: num(5000), Gain: in("twice what the holidays need", "dư gấp đôi mức cần ngày lễ")},
						{Label: in("Small plan", "Gói nhỏ"), Then: in("$20 a month", "20 $ mỗi tháng"), Reply: in("the small plan for the search", "máy tìm kiếm: gói nhỏ"), Value: num(2000), Lose: in("500 orders a day too few in the holidays", "ngày lễ thiếu khoảng 500 đơn mỗi ngày")},
						{Label: in("Large plan", "Gói lớn"), Then: in("$110 a month", "110 $ mỗi tháng"), Reply: in("the large plan for the search", "máy tìm kiếm: gói lớn"), Value: num(8000), Lose: in("most of it is never used", "phần lớn không dùng tới")}},
					Measure: in("orders a day", "đơn mỗi ngày"), Need: 2500,
					Because: in("Enough for the holidays, at less than half the price of the large one.", "Đủ cho ngày lễ, chưa bằng nửa giá gói lớn."),
					Undo:    model.UndoYes, Risk: in("a change of plan takes 10 minutes", "đổi gói mất 10 phút"),
					About:  in("The search shows a product while the customer types its name. Today there are 1,300 orders a day.", "Máy tìm kiếm hiện món hàng khi khách đang gõ tên. Hôm nay có 1.300 đơn mỗi ngày."),
					Unsure: in("We calculated the number of the large plan. We did not measure it.", "Số của gói lớn là số tính ra. Chưa ai đo thật.")}},
			{ID: "s-sign", Kind: model.ItemYou, At: ago(4 * h), Due: in("tomorrow", "ngày mai"), Do: in("Sign page 3 of the contract", "Ký trang 3 của hợp đồng"), Text: in("Print page 3 of the contract, sign it and send Mia a photo of it", "In trang 3 của hợp đồng, ký rồi gửi ảnh cho Mia")},
			{ID: "s-fair", Kind: model.ItemYou, At: ago(5 * day), Due: time.Unix(ago(2*day), 0).Format("02/01"), Do: in("Ask the winter fair for a table", "Hỏi hội chợ mùa đông một bàn bày hàng"), Text: in("Ask the winter fair if Corner Shop gets a table near the door.", "Hỏi hội chợ mùa đông xem Corner Shop có được bàn gần cửa không.")},
			{ID: "s-date", Kind: model.ItemDate, At: ago(3 * h), Due: in("in 2 days, 17:00", "2 ngày nữa, 17:00"), Text: in("the signed contract is due", "hạn nhận hợp đồng đã ký")},
		}}
	shop.At, shop.Seen = ago(58*m), ago(3*h)

	storage := model.Matter{ID: "storage", Title: "Storage", Group: own, Match: []string{"Storage"},
		Now:  in("A trial restore from the new storage brought back 40 of 40 orders.", "Lần khôi phục thử từ kho mới trả về đủ 40 trên 40 đơn."),
		Next: in("Decide if PROD switches to the new storage tonight.", "Hãy quyết định tối nay PROD có chuyển sang kho mới không."),
		Items: []model.Item{
			{ID: "st-said", Kind: model.ItemSaid, Who: "data", At: ago(19 * h), Text: in("“Trial restore: 40 of 40 orders came back right, in 12 minutes.”", "“Khôi phục thử: đúng 40 trên 40 đơn, mất 12 phút.”")},
			{ID: "st-dec", Kind: model.ItemDecided, At: ago(2 * day), Text: in("The old copies stay for 30 days after the switch.", "Bản sao cũ được giữ 30 ngày sau khi chuyển.")},
			{ID: "st-link", Kind: model.ItemLink, At: ago(19 * h), URL: "https://git.example.com/data/pull/91", Text: in("the change that switches the storage", "thay đổi để chuyển kho")},
		}}
	storage.At, storage.Seen = ago(19*h), ago(18*h)

	app := model.Matter{ID: "app", Title: "Shop App", Group: own, Match: []string{"Shop App"},
		Now: in("Upload the beta with your account. The team tested it on six phones.", "Hãy tải bản beta lên bằng tài khoản của bạn. Đội đã thử nó trên sáu máy."),
		Items: []model.Item{
			{ID: "a-said", Kind: model.ItemSaid, Who: "mobile", At: ago(141 * m), Text: in("“The upload on the store needs your own account.”", "“Tải lên store cần tài khoản của chính bạn.”")},
			{ID: "a-menu", Kind: model.ItemYou, At: ago(3 * h), Do: in("Merge the page with the new menu (1482)", "Merge trang có menu mới (1482)"), Text: in("Merge change 1482. It puts the new menu on the start page of the app, and all tests pass.", "Merge thay đổi 1482. Thay đổi này đưa menu mới lên trang đầu của app, và mọi test đều đạt."), URL: "https://git.example.com/app/pull/1482"},
			{ID: "a-date", Kind: model.ItemDate, At: ago(3 * day), Due: in("in 4 days", "4 ngày nữa"), Text: in("last day for the beta in the store", "hạn nộp bản beta lên store")},
		}}
	app.At, app.Seen = ago(141*m), ago(2*h)

	norling := model.Matter{ID: "norling", Title: "Norling", Group: clients, With: "Ana",
		Now:  in("Ana has the sketch of the planting calendar. She shows it to her gardeners first.", "Ana đã nhận bản phác lịch trồng cây. Chị ấy đưa cho các thợ vườn xem trước."),
		Next: in("Nothing to do until Ana sends the list of spring plants.", "Chưa cần làm gì cho tới khi Ana gửi danh sách cây mùa xuân."),
		Items: []model.Item{
			{ID: "n-sent", Kind: model.ItemSent, Who: you, Mine: true, At: ago(5 * h), Text: in("Sent the sketch of the planting calendar", "Gửi bản phác lịch trồng cây"),
				Body: in("Hi Ana, here is the sketch of the calendar.\n\nEach month is one page: what to sow, what to plant out, what to cut back.\nA plant shows its photo, its name and how much sun it wants.\n\nI fill it in when your list of spring plants is here.",
					"Chào Ana, đây là bản phác của cuốn lịch.\n\nMỗi tháng là một trang: gieo gì, trồng gì ra vườn, cắt tỉa gì.\nMỗi cây có ảnh, tên và lượng nắng nó cần.\n\nTôi điền vào khi có danh sách cây mùa xuân của chị.")},
			{ID: "n-said", Kind: model.ItemSaid, Who: "Ana", At: ago(6 * h), Text: in("“One page for each month is easier to read than one long list.”", "“Mỗi tháng một trang dễ đọc hơn một danh sách dài.”")},
			{ID: "n-wait-1", Kind: model.ItemOthers, Who: "Ana", At: ago(5 * h), Text: in("sends the list of spring plants", "gửi danh sách cây mùa xuân")},
			{ID: "n-wait-2", Kind: model.ItemOthers, Who: "Ana", At: ago(5 * h), Text: in("asks her gardeners which months are the busy ones", "hỏi các thợ vườn tháng nào bận nhất")},
			{ID: "n-dec-1", Kind: model.ItemDecided, At: ago(6 * h), Text: in("One page for each month, not one long list.", "Mỗi tháng một trang, không phải một danh sách dài.")},
			{ID: "n-dec-2", Kind: model.ItemDecided, At: ago(5 * h), Text: in("Plant names in plain words, the Latin name small beside them.", "Tên cây viết bằng lời thường, tên Latin nhỏ bên cạnh.")},
			{ID: "n-print", Kind: model.ItemYou, At: ago(7 * h), Text: in("Change the print shop for the calendar? The old one was late twice in November; the new one costs 8 % more, and nobody has seen its pages yet. If you agree, reply \"change the print shop\".",
				"Đổi nhà in cho cuốn lịch không? Nhà in cũ trễ 2 lần trong tháng 11; nhà mới đắt hơn 8 %, và chưa ai xem tờ in của họ. Nếu đồng ý, hãy nhắn \"đổi nhà in\".")},
			{ID: "n-date", Kind: model.ItemDate, At: ago(7 * h), Due: in("in 2 days, 15:00", "2 ngày nữa, 15:00"), Text: in("look through the calendar with Ana", "xem cuốn lịch cùng Ana")},
		}}
	norling.At, norling.Seen = ago(5*h), ago(4*h)

	list := []model.Matter{dana, shop, storage, app, norling}
	for _, q := range []struct{ id, en, vi, now, nowVi string }{
		{"news", "Newsletter", "Bản tin", "The December letter went out to 412 readers.", "Thư tháng 12 đã gửi tới 412 người đọc."},
		{"tax", "Tax export", "Xuất thuế", "The export waits for the test window of the tax office.", "Bản xuất chờ khung giờ thử của cơ quan thuế."},
		{"photos", "Product photos", "Ảnh sản phẩm", "All 600 photos have the right size.", "Cả 600 ảnh đã đúng kích cỡ."},
	} {
		at := ago(30 * h)
		list = append(list, model.Matter{ID: q.id, Title: in(q.en, q.vi), Group: own, Now: in(q.now, q.nowVi), At: at, Seen: at})
	}
	if calm { // nothing waits: what was written is sent
		for i := range list {
			for k := range list[i].Items {
				if x := &list[i].Items[k]; x.Waits() {
					x.Done = true
				}
			}
			list[i].Seen = list[i].At
		}
		list[0].Now = in("Dana has the answer about the photos.", "Dana đã nhận câu trả lời về ảnh.")
	}
	return list
}
