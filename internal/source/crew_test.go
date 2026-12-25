package source

import (
	"context"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

func TestTeam(t *testing.T) {
	sh := func(script string) []string { return []string{"/bin/sh", "-c", script} }
	mates, err := Team(context.Background(), sh(`cat <<'E'
{"mates":[{"name":"shop","tasks":[
 {"id":"shop/a","title":"A\u001b[31m","state":"done","clear":true,"links":[{"label":"#1","url":"https://git.example.com/1"},{"label":"x","url":"javascript:x"}]},
 {"id":"shop/b","state":"waiting","clear":true},{"id":"shop/c","state":"soon"},{"title":"no id"}]}]}
E`), nil, 5*time.Second)
	if err != nil || len(mates) != 1 || len(mates[0].Tasks) != 3 {
		t.Fatalf("%v %+v", err, mates)
	}
	a, b, c := mates[0].Tasks[0], mates[0].Tasks[1], mates[0].Tasks[2]
	if a.Title != "A" || !a.Clear || len(a.Links) != 1 {
		t.Errorf("%+v", a)
	}
	if b.Clear || b.Title != "shop/b" {
		t.Errorf("a task that waits can be cleared: %+v", b)
	}
	if c.State != model.CrewWaiting {
		t.Errorf("a state nobody knows is %q", c.State)
	}
	_, err = Team(context.Background(), sh(`read x; echo "$x" >&2; exit 1`), []string{"shop/a"}, 5*time.Second)
	if err == nil || err.Error() != `{"do":"clear","tasks":["shop/a"]}` {
		t.Errorf("%v", err)
	}
}
