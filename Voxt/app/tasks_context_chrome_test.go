package main

import (
	"context"
	"strings"
	"testing"
)

func TestTaskChromeDraft(t *testing.T) {
	const raw = "https://github.com/a/b?foo=private"
	for _, mode := range []string{"attach", "removed", "switch", "changed"} {
		t.Run(mode, func(t *testing.T) {
			a, tt, runs := newTasksApp(t)
			f := &taskFiles{names: "Chrome · github.com"}
			a.tasks.selection.files = f
			finish := holdTaskPosts(a)
			current := func() string {
				if mode == "changed" {
					return "https://other.com/"
				}
				return raw
			}
			a.readApprovedChrome(f, "", raw, current, func(context.Context, string) (string, error) {
				if mode == "changed" {
					t.Error("read after switch")
				}
				return "example body", nil
			})
			switch mode {
			case "removed":
				a.removeTaskFiles()
			case "switch":
				a.tasks.to = "other"
				a.tasks.selection.files = nil
			}
			finish()
			got := taskContext(a.tasks.selection)
			if len(*runs) != 0 || strings.Contains(got, "private") {
				t.Fatal("sent early or leaked URL")
			}
			if mode == "attach" {
				if !strings.Contains(got, "example body") || f.blocked() {
					t.Fatal(got)
				}
				frames(tt)
				a.removeTaskFiles()
				if taskContext(a.tasks.selection) != "" {
					t.Fatal("still attached")
				}
			} else if got != "" || f.text != "" {
				t.Fatal("stale data")
			}
		})
	}
}
