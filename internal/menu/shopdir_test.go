package menu

import "testing"

func TestShopDirectoryEditListSearch(t *testing.T) {
	env := newMenuEnv(t)
	// Edit: machines, controller, CAM (a pipe code is stripped), then list.
	input := "e" + "Router, laser\r" + "GRBL\r" + "Rotato|12CAM Pro\r" + "\r" + "q"
	r := env.runCmd("SHOPDIRECTORY", env.caller, "", input)
	if r.err != nil {
		t.Fatalf("err = %v", r.err)
	}
	if !r.has("Your entry is shown to every caller.", "Saved.") {
		t.Errorf("edit output:\n%s", r.text())
	}
	u, _ := env.diskUser(2)
	if u.Machines != "Router, laser" || u.Controller != "GRBL" || u.CAMSoftware != "Rotato12CAM Pro" {
		t.Fatalf("saved profile = %q / %q / %q", u.Machines, u.Controller, u.CAMSoftware)
	}

	r = env.runCmd("SHOPDIRECTORY", env.caller, "", "s"+"grbl laser\r"+"q")
	if !r.has("SHOP DIRECTORY: grbl laser", "Caller", "Router, laser") {
		t.Errorf("search output:\n%s", r.text())
	}
	r = env.runCmd("SHOPDIRECTORY", env.caller, "", "s"+"lathe\r"+"q")
	if !r.has("(0 shown)", "Nobody yet.") {
		t.Errorf("no-match output:\n%s", r.text())
	}

	// A dash clears a field, Enter keeps one.
	r = env.runCmd("SHOPDIRECTORY", env.caller, "", "e"+"\r"+"-\r"+"\r"+"\r"+"q")
	u, _ = env.diskUser(2)
	if u.Machines != "Router, laser" || u.Controller != "" || u.CAMSoftware != "Rotato12CAM Pro" {
		t.Errorf("after keep/clear = %q / %q / %q", u.Machines, u.Controller, u.CAMSoftware)
	}
}
