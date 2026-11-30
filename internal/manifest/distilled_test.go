package manifest

import "testing"

func TestDistilledWarnings(t *testing.T) {
	doc, err := Load("testdata/minimax-wrong-schedule.json")
	if err != nil {
		t.Fatal(err)
	}
	is := Validate(doc, false)
	if len(is.Exactly("/fixed/scheduler")) == 0 {
		t.Errorf("no warning for scheduler simple: %v", is)
	}
	if len(is.Exactly("/inputs/1/bind")) == 0 {
		t.Errorf("no warning for an editable cfg: %v", is)
	}
}
