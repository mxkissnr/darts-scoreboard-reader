package ocr

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"testing"
	"time"
)

// steadyBudget is what a frame may cost once its fields are cached: the live
// state must never wait for work that changes nothing.
const steadyBudget = 10 * time.Millisecond

// TestSteadyFrameStaysFast reads each golden frame again and again: after
// the first reading no field goes to tesseract and a frame stays under
// steadyBudget. Skips without the local broadcast crops.
func TestSteadyFrameStaysFast(t *testing.T) {
	needTesseract(t)
	b, err := os.ReadFile("testdata/golden.json")
	if os.IsNotExist(err) {
		t.Skip("no local testdata (broadcast crops are not committed)")
	}
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		img := band(t, "testdata/sb_"+id+".png", "testdata/t180_"+id+".png")
		rd := NewReader()
		rd.overlaySeen = time.Now()
		ctx := context.Background()
		if _, _, err := rd.Frame(ctx, img, 3840, 2160); err != nil {
			t.Fatal(err)
		}
		rd.TakeTesseractFields()
		const n = 20
		start := time.Now()
		for range n {
			if _, _, err := rd.Frame(ctx, img, 3840, 2160); err != nil {
				t.Fatal(err)
			}
		}
		avg := time.Since(start) / n
		if got := rd.TakeTesseractFields(); len(got) != 0 {
			t.Errorf("%s: steady frames went to tesseract: %v", id, got)
		}
		t.Logf("%s: %v per frame", id, avg)
		if avg > steadyBudget {
			t.Errorf("%s: %v per frame, budget %v", id, avg, steadyBudget)
		}
	}
}
