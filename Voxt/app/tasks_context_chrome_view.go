package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/sgl-project/sglang-omni/Voxt/internal/i18n"
	"github.com/sgl-project/sglang-omni/Voxt/internal/icons"
)

func chromeDraftButton(c *ui.Context, draft *taskDraftViewState, actions tasksActions) {
	if draft.Attachment == "" && iconButton(c.Key("chrome-source"), icons.Global, i18n.T("Add the current Chrome page")).Disabled(draft.Sending).Clicked() {
		actions.attachChrome(draft.To)
	}
}
