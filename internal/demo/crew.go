package demo

import (
	"context"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// clears is how long an invented mate takes to clear a task.
const clears = 8 * time.Second

// crew are the invented tasks of every mate, also what is not cleared yet. The
// caller holds the lock.
func (f *Fleet) crew(now time.Time) []model.Crew {
	in := func(en, vi string) string {
		if f.cfg.Lang == "vi" {
			return vi
		}
		return en
	}
	you, reviewer := in("you", "bạn"), in("reviewer", "reviewer")
	link := func(label, path string) []words.Link {
		return []words.Link{{Label: label, URL: "https://git.example.com/" + path}}
	}
	task := func(id, state string, ago int, waits, title, note, why string, links []words.Link) model.CrewTask {
		return model.CrewTask{ID: id, Title: title, State: state, Waits: waits, Note: note, Why: why, Links: links, At: now.Unix() - int64(ago)*60}
	}
	merged := func(id string, ago int, title, note, label, path string) model.CrewTask {
		t := task(id, model.CrewDone, ago, "", title, note, label+" "+in("is merged; the copy holds nothing that is not saved; no question is open", "đã merge; bản copy không còn gì chưa lưu; không còn câu hỏi nào chờ"), link(label, path))
		t.Clear = true
		return t
	}
	isRun, open := in("the mate works on it now", "mate đang làm việc này"), in("the mate has not said that it is done", "mate chưa báo xong")
	list := []model.Crew{
		{Name: "shop-api", Tasks: []model.CrewTask{
			task("shop-api/order-search", model.CrewDoing, 8, "", in("Order search", "Tìm kiếm đơn hàng"), "Fixing one result in the wrong order; every other test passes.", isRun, link("#214", "shop/pull/214")),
			task("shop-api/refunds", model.CrewWaiting, 103, in("the bank", "ngân hàng"), in("Refunds on staging", "Hoàn tiền trên staging"), "The bank has not opened its refund sandbox.", open, nil),
			task("shop-api/slow-orders", model.CrewWaiting, 340, reviewer, in("Faster list of orders", "Danh sách đơn nhanh hơn"), "The list opens in 0.2 s. Waiting for a review.", open, link("#209", "shop/pull/209")),
			merged("shop-api/order-index", 91, in("Smaller search index", "Index tìm kiếm nhỏ hơn"), "The search index takes half the space.", "#207", "shop/pull/207"),
			merged("shop-api/old-endpoints", 1500, in("Remove unused endpoints", "Bỏ các endpoint không dùng"), "Unused endpoints are gone.", "#198", "shop/pull/198"),
		}},
		{Name: "data", Tasks: []model.CrewTask{
			task("data/invoice-export", model.CrewWaiting, 72, in("the tax office", "cục thuế"), in("Invoice export", "Xuất hoá đơn"), "The tax office opens its test system from 07:30 to 08:30.", open, link("#88", "data/pull/88")),
			task("data/move-backups", model.CrewWaiting, 130, you, in("Move the backups to the new storage", "Chuyển sao lưu sang kho mới"), "The first full copy is in the new storage and a restore works.",
				in("merged, and PROD still has to be switched after your yes", "đã merge, còn bước chuyển PROD sau khi bạn đồng ý"), link("#91", "data/pull/91")),
			task("data/old-databases", model.CrewWaiting, 2640, you, in("Delete three old test databases", "Xoá ba database test cũ"), "Nobody has opened them since spring.", in("a question to you is open", "còn câu hỏi bạn chưa trả lời"), nil),
		}},
		{Name: "mobile", Tasks: []model.CrewTask{
			task("mobile/store-beta", model.CrewWaiting, 141, you, in("Send the beta to the app store", "Gửi bản beta lên kho ứng dụng"), "The upload on the store needs your own account.", open, nil),
			merged("mobile/dark-icons", 292, in("Dark icons", "Icon cho nền tối"), "The dark icons are in the app.", "#61", "shop-app/pull/61"),
		}},
		{Name: "laptop-2", Tasks: []model.CrewTask{
			task("laptop-2/photo-import", model.CrewWaiting, 58, in("the client", "khách"), in("Import the product photos", "Nhập ảnh sản phẩm"), "Nine photos have no product, the list is with the client.", open, nil),
		}},
	}
	for i := range list {
		left := list[i].Tasks[:0]
		for _, t := range list[i].Tasks {
			if at, asked := f.cleared[t.ID]; asked && now.Sub(at) >= clears {
				continue
			} else if asked {
				t.State, t.Clear, t.Why = model.CrewClearing, false, in("the mate checks it once more and clears it", "mate đang kiểm tra lại rồi dọn")
			}
			left = append(left, t)
		}
		list[i].Tasks = left
	}
	return list
}

// CanClear is always true: nothing real is cleared.
func (f *Fleet) CanClear() bool { return true }

// Clear lets the invented mates clear tasks. They are gone a little later.
func (f *Fleet) Clear(_ context.Context, tasks []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cleared == nil {
		f.cleared = map[string]time.Time{}
	}
	for _, id := range tasks {
		f.cleared[id] = time.Now()
	}
	if f.changed != nil {
		time.AfterFunc(clears+time.Second, f.changed)
	}
	return nil
}
