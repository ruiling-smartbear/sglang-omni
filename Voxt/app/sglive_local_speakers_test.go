package main

import (
	"github.com/sgl-project/sglang-omni/Voxt/internal/meeting"
	"github.com/sgl-project/sglang-omni/Voxt/internal/sglive"
	"testing"
)

func TestLocalSpeakerExperiment(t *testing.T) {
	a, _, _ := newTestApp(t)
	old := setLocalSpeakers
	t.Cleanup(func() { setLocalSpeakers = old })
	var events string
	setLocalSpeakers = func(_ *sglive.Run, on bool) {
		if on {
			events += "+"
		} else {
			events += "-"
		}
	}
	a.prefs.Features.SGLive.On = true
	a.bar.process = &sglive.Run{}
	a.bar.view.Phase = sgliveOpen
	a.syncLocalSpeakers()
	if events != "" {
		t.Fatal("local experiment enabled by default")
	}
	a.prefs.Features.SGLive.LocalSpeakers = true
	for _, state := range []meeting.State{meeting.StateIdle, meeting.StateIdle, meeting.StateStarting, meeting.StateRecording, meeting.StatePaused, meeting.StateIdle} {
		a.meetSnap.State = state
		a.syncLocalSpeakers()

	}
	a.prefs.Features.SGLive.LocalSpeakers = false
	a.syncLocalSpeakers()
	if events != "+-+-" {
		t.Fatal(events)
	}
}

func TestLocalSpeakerSettings(t *testing.T) {
	old := sgliveShipped
	t.Cleanup(func() { sgliveShipped = old })
	sgliveShipped = func() bool { return true }
	a, _, tt := newTestApp(t)
	a.navigate("/settings/experiments")
	frames(tt)
	for _, want := range []bool{true, false} {
		if err := tt.ClickControl("SG Live local multi-speaker control"); err != nil {
			t.Fatal(err)
		}
		frames(tt)
		if a.settings.Get().Features.SGLive.LocalSpeakers != want {
			t.Fatal(want)
		}
	}
}
