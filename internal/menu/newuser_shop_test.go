package menu

import "testing"

func TestShopAnswersVouchAndNote(t *testing.T) {
	if (shopAnswers{}).vouched() {
		t.Fatal("two noes vouched")
	}
	if !(shopAnswers{ownsMachine: true}).vouched() || !(shopAnswers{rotatoCAM: true}).vouched() {
		t.Fatal("a yes did not vouch")
	}
	if got := (shopAnswers{ownsMachine: true}).summary(); got != "CNC owner: yes, RotatoCAM Pro: no" {
		t.Fatalf("summary %q", got)
	}
	if got := (shopAnswers{rotatoCAM: true}).summary(); got != "CNC owner: no, RotatoCAM Pro: yes" {
		t.Fatalf("summary %q", got)
	}
}
