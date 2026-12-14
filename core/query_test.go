package core

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type queryExtra struct{ N int }

func TestTypedQueryMatchAndWrite(t *testing.T) {
	w := NewWorld()
	mustQueryEntity(t, w, queryPos{X: 1, Y: 2}, queryVel{X: 3, Y: 4})
	mustQueryEntity(t, w, queryPos{X: 5, Y: 6}, queryVel{X: 7, Y: 8}, queryTag{})

	q := NewQuery2[queryPos, queryVel](w)
	seen := 0
	for _, row := range q.Execute() {
		seen++
		row.A.X += row.B.X
	}
	if seen != 2 {
		t.Fatalf("matched %d rows, want 2", seen)
	}
	for _, id := range []EntityID{1, 2} {
		p, ok := NewEntity(id).Component[queryPos](w)
		if !ok {
			t.Fatalf("entity %d missing queryPos", id)
		}
		v, _ := NewEntity(id).Component[queryVel](w)
		if want := map[EntityID]float64{1: 4, 2: 12}[id]; p.X != want {
			t.Errorf("entity %d pos.X = %v, want %v (pos + vel written in place)", id, p.X, want)
		}
		_ = v
	}
}

func TestTypedQueryExclude(t *testing.T) {
	w := NewWorld()
	mustQueryEntity(t, w, queryPos{}, queryTag{})
	mustQueryEntity(t, w, queryPos{})

	q := NewQuery1[queryPos](w).Exclude[queryTag]()
	count := 0
	for range q.Execute() {
		count++
	}
	if count != 1 {
		t.Fatalf("matched %d rows, want 1 (tagged entity excluded)", count)
	}
}

func TestTypedQueryWhere(t *testing.T) {
	w := NewWorld()
	mustQueryEntity(t, w, queryPos{X: 1})
	mustQueryEntity(t, w, queryPos{X: 10})

	q := NewQuery1[queryPos](w).Where(func(ent Entity, p *queryPos) bool {
		return p.X >= 10
	})
	count := 0
	for e, row := range q.Execute() {
		count++
		if row.A.X != 10 || e.ID() != 2 {
			t.Errorf("row = %v @ %d, want X=10 @ 2", row.A, e.ID())
		}
	}
	if count != 1 {
		t.Fatalf("matched %d rows, want 1", count)
	}
}

func TestTypedQueryFirst(t *testing.T) {
	w := NewWorld()
	mustQueryEntity(t, w, queryPos{X: 1})
	mustQueryEntity(t, w, queryPos{X: 2})

	q := NewQuery1[queryPos](w)
	e, p, ok := q.First()
	if !ok || e.ID() != 1 || p.X != 1 {
		t.Fatalf("First = %v, %v, %v; want entity 1, X=1, true", e.ID(), p, ok)
	}

	empty := NewQuery1[queryTag](w)
	if _, _, ok := empty.First(); ok {
		t.Fatal("First on empty match should report false")
	}
}

func TestTypedQueryFirstReturnsCopies(t *testing.T) {
	w := NewWorld()
	entity := mustQueryEntity(t, w, queryPos{X: 1}, trackHealth{Amount: 10})

	q := NewQuery2[queryPos, trackHealth](w)
	_, p, h, ok := q.First()
	if !ok {
		t.Fatal("First found no match")
	}
	w.AdvanceTick()
	// Mutating the returned values must not reach storage, even after a tick.
	p.X = 99
	h.Amount = 99

	gotP, _ := entity.Component[queryPos](w)
	gotH, _ := entity.Component[trackHealth](w)
	if gotP.X != 1 || gotH.Amount != 10 {
		t.Fatalf("world changed through First copies: pos=%v health=%v, want X=1 Amount=10", gotP, gotH)
	}
}

func TestTypedQueryEarlyBreak(t *testing.T) {
	w := NewWorld()
	for i := 0; i < 5; i++ {
		mustQueryEntity(t, w, queryPos{X: float64(i)})
	}
	q := NewQuery1[queryPos](w)
	count := 0
	for range q.Execute() {
		count++
		break
	}
	if count != 1 {
		t.Fatalf("first pass visited %d rows, want 1", count)
	}
	// An early-stopped pass still advances the watermark; the query runs again.
	count = 0
	for range q.Execute() {
		count++
	}
	if count != 5 {
		t.Fatalf("second pass visited %d rows, want 5", count)
	}
}

func TestTypedQueryChangedWatermark(t *testing.T) {
	w := NewWorld()
	mustQueryEntity(t, w, queryPos{X: 1}, trackHealth{Amount: 100})

	q := NewQuery2[queryPos, trackHealth](w).Changed()
	writers := NewQuery2[queryPos, trackHealth](w)
	count := func() int {
		n := 0
		for range q.Execute() {
			n++
		}
		return n
	}
	if n := count(); n != 1 {
		t.Fatalf("first pass matched %d rows, want 1 (first pass admits all)", n)
	}
	w.AdvanceTick()
	if n := count(); n != 0 {
		t.Fatalf("pass after tick advance without writes matched %d rows, want 0", n)
	}
	w.AdvanceTick()
	for _, row := range writers.Execute() {
		row.A.X += 1
		row.MarkChanged()
	}
	w.AdvanceTick()
	if n := count(); n != 1 {
		t.Fatalf("pass after write+MarkChanged matched %d rows, want 1", n)
	}
	w.AdvanceTick()
	if n := count(); n != 0 {
		t.Fatalf("pass without new writes matched %d rows, want 0", n)
	}
}

func TestTypedQueryChangedSeesWriteAfterAdvanceTickDuringPass(t *testing.T) {
	w := NewWorld()
	e := mustQueryEntity(t, w, trackHealth{Amount: 1})

	q := NewQuery1[trackHealth](w).Changed()
	count := func() int {
		n := 0
		for range q.Execute() {
			n++
		}
		return n
	}
	// Stamp a write after the pass tick.
	for range q.Execute() {
		w.AdvanceTick()
		if err := e.SetComponent(w, trackHealth{Amount: 2}); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(); n != 1 {
		t.Fatalf("pass after mid-pass write matched %d rows, want 1 (stamp at a later tick must not be hidden by the archetype skip)", n)
	}
	if n := count(); n != 0 {
		t.Fatalf("pass without new writes matched %d rows, want 0", n)
	}
}

func TestTypedQueryMarkChangedStampsAllRowTypes(t *testing.T) {
	w := NewWorld()
	mustQueryEntity(t, w, trackHealth{Amount: 1}, trackMana{Amount: 2})

	q := NewQuery2[trackHealth, trackMana](w).Changed()
	for range q.Execute() { // first pass, watermark set
	}
	w.AdvanceTick()
	for _, row := range NewQuery2[trackHealth, trackMana](w).Execute() {
		row.MarkChanged()
	}
	w.AdvanceTick()
	if n := countRows(q); n != 1 {
		t.Fatalf("after MarkChanged, Changed pass matched %d rows, want 1", n)
	}
}

func TestTypedQueryMarkChangedTStampsOnlyT(t *testing.T) {
	w := NewWorld()
	e := mustQueryEntity(t, w, trackHealth{Amount: 1}, trackMana{Amount: 2})
	w.AdvanceTick()
	for _, row := range NewQuery2[trackHealth, trackMana](w).Execute() {
		row.MarkChangedT[trackHealth]()
	}
	_, hChanged, _ := e.ChangedOn[trackHealth](w)
	_, mChanged, _ := e.ChangedOn[trackMana](w)
	if hChanged != w.Tick() {
		t.Fatalf("trackHealth changed tick = %d, want %d", hChanged, w.Tick())
	}
	if mChanged == w.Tick() {
		t.Fatalf("trackMana changed tick = %d, want untouched (MarkChangedT stamps only T)", mChanged)
	}
}

func countRows(q *Query2[trackHealth, trackMana]) int {
	n := 0
	for range q.Execute() {
		n++
	}
	return n
}

func TestTypedQueryAddedRequiresTracked(t *testing.T) {
	w := NewWorld()
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("Added without a tracked type should panic")
		}
	}()
	NewQuery1[queryPos](w).Added()
}

func TestTypedQueryReentrantPanics(t *testing.T) {
	w := NewWorld()
	mustQueryEntity(t, w, queryPos{})
	q := NewQuery1[queryPos](w)
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("nested Execute on the same query should panic")
		}
	}()
	for range q.Execute() {
		for range q.Execute() {
		}
	}
}

func TestTypedQueryWhereStructuralChangePanics(t *testing.T) {
	w := NewWorld()
	mustQueryEntity(t, w, queryPos{X: 1})
	other := mustQueryEntity(t, w, queryPos{X: 2})
	q := NewQuery1[queryPos](w).Where(func(ent Entity, p *queryPos) bool {
		_ = w.DestroyEntity(other)
		return false
	})
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("structural change inside Where should panic")
		}
	}()
	for range q.Execute() {
	}
}

func TestTypedQueryAritySmoke(t *testing.T) {
	w := NewWorld()
	mustQueryEntity(t, w, queryPos{}, queryVel{}, queryTag{}, trackHealth{}, trackMana{}, queryExtra{})

	for _, tc := range []struct {
		name string
		run  func() int
	}{
		{"Query1", func() int { return countRows1(NewQuery1[queryPos](w)) }},
		{"Query2", func() int { return countRows2(NewQuery2[queryPos, queryVel](w)) }},
		{"Query3", func() int { return countRows3(NewQuery3[queryPos, queryVel, queryTag](w)) }},
		{"Query4", func() int {
			n := 0
			for range NewQuery4[queryPos, queryVel, queryTag, trackHealth](w).Execute() {
				n++
			}
			return n
		}},
		{"Query5", func() int {
			n := 0
			for range NewQuery5[queryPos, queryVel, queryTag, trackHealth, trackMana](w).Execute() {
				n++
			}
			return n
		}},
		{"Query6", func() int {
			n := 0
			for range NewQuery6[queryPos, queryVel, queryTag, trackHealth, trackMana, queryExtra](w).Execute() {
				n++
			}
			return n
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if n := tc.run(); n != 1 {
				t.Fatalf("%s matched %d rows, want 1", tc.name, n)
			}
		})
	}
}

func countRows1(q *Query1[queryPos]) int {
	n := 0
	for range q.Execute() {
		n++
	}
	return n
}

func countRows2(q *Query2[queryPos, queryVel]) int {
	n := 0
	for range q.Execute() {
		n++
	}
	return n
}

func countRows3(q *Query3[queryPos, queryVel, queryTag]) int {
	n := 0
	for range q.Execute() {
		n++
	}
	return n
}

func TestQueryGenUpToDate(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "query_gen.go")
	cmd := exec.Command("go", "run", "./genquery", "-out", tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go run ./genquery: %v\n%s", err, out)
	}
	want, err := os.ReadFile("query_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("query_gen.go is stale; run go generate ./core")
	}
}
