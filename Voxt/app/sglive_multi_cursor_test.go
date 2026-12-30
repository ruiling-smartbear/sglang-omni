package main

import (
	"runtime"
	"slices"
	"testing"
)

func TestSGLiveMultiCursorExperiment(t *testing.T) {
	old := sgliveShipped
	t.Cleanup(func() { sgliveShipped = old })
	sgliveShipped = func() bool { return true }
	a, _, tt := newTestApp(t)
	a.navigate("/settings/experiments")
	frames(tt)
	const title = "SG Live multi-cursor control"
	if a.settings.Get().Features.SGLive.MultiCursor || has(tt, title) != (runtime.GOOS == "darwin") {
		t.Fatalf("unexpected initial state: %q", firstTexts(tt))
	}
	if runtime.GOOS == "darwin" {
		for _, want := range []bool{true, false} {
			if err := tt.ClickControl(title); err != nil {
				t.Fatal(err)
			}
			frames(tt)
			if a.settings.Get().Features.SGLive.MultiCursor != want {
				t.Fatalf("multi-cursor setting not saved as %t", want)
			}
		}
	}
	sgliveShipped = func() bool { return false }
	frames(tt)
	if has(tt, title) {
		t.Fatal("multi-cursor switch shown without the bundled gateway")
	}
}

func TestSGLiveMultiCursorSwitch(t *testing.T) {
	b := newBarApp(t, "")
	for i, enabled := range []bool{false, true, false} {
		b.openSGLive(false)
		b.phase(sgliveOpen)
		if args := b.gateway.Runs(t)[i].Args; slices.Contains(args, "--multi-cursor") != (enabled && runtime.GOOS == "darwin") {
			t.Fatalf("run %d: arguments %q", i, args)
		}
		b.setSGLiveMultiCursor(!enabled)
		if runtime.GOOS == "darwin" && b.sgliveNow().Phase != sgliveClosed {
			t.Fatal("changing the multi-cursor switch left the bar open")
		}
		b.closeSGLive()
	}
	b.quit()
	b.noneLeft()
}
