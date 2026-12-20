package browsh

import (
	"testing"

	"github.com/gdamore/tcell"
)

func TestEnterOnlyAddsNewLineToMultiLineBoxes(t *testing.T) {
	for _, test := range []struct {
		name           string
		submitsOnEnter bool
		expected       string
	}{
		{"textarea", false, "a\n"},
		{"search box textarea", true, "a"},
	} {
		t.Run(test.name, func(t *testing.T) {
			box := newInputBox("0")
			box.TagName = "TEXTAREA"
			box.Width = 20
			box.Height = 1
			box.SubmitsOnEnter = test.submitsOnEnter
			box.text = []rune("a")
			box.textCursor = 1
			activeInputBox = box
			defer func() { activeInputBox = nil }()

			enter := tcell.NewEventKey(tcell.KeyEnter, '\r', tcell.ModNone)
			if isMultiLineEnter(enter) == test.submitsOnEnter {
				t.Errorf("ENTER forwarded to the browser: %v", !test.submitsOnEnter)
			}
			box.handleEnterKey(tcell.ModNone)
			if string(box.text) != test.expected {
				t.Errorf("got %q, expected %q", string(box.text), test.expected)
			}
		})
	}
}
