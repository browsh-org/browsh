package browsh

import (
	"fmt"
	"log/slog"
	"unicode/utf8"

	"github.com/gdamore/tcell"
	"github.com/spf13/viper"
)

const (
	maxTabWidth   = 20
	closeTabLabel = " × "
	newTabLabel   = " + "
)

// A button in the URL bar
type uiButton struct {
	label string
	click func()
}

// The buttons to the left of the URL. There's a space on both sides of each icon, so that
// they're easier to hit.
var urlBarButtons = []uiButton{
	{" ← ", historyBack},
	{" → ", historyForward},
	{" ↻ ", reloadPage},
}

// Where the URL starts, so right after the buttons
var urlBarX = urlBarButtonsWidth()

var urlInputBox = inputBox{
	X:        urlBarX,
	Y:        1,
	Height:   1,
	text:     nil,
	FgColour: [3]int32{255, 255, 255},
	bgColour: [3]int32{-1, -1, -1},
}

// Render tabs, URL bar, status messages, etc
func renderUI() {
	renderTabs()
	renderURLBar()
}

// Write a simple text string to the screen.
// Not for use in the browser frames themselves. If you want anything to appear in
// the browser that must be done through the webextension.
func writeString(x, y int, str string, style tcell.Style) {
	xOriginal := x
	if viper.GetBool("http-server-mode") {
		slog.Info(str)
		return
	}
	for _, c := range str {
		if string(c) == "\n" {
			y++
			x = xOriginal
			continue
		}
		screen.SetCell(x, y, style, c)
		x++
	}
}

func fillLineToEnd(x, y int) {
	width, _ := screen.Size()
	for i := x; i < width-1; i++ {
		writeString(i, y, " ", tcell.StyleDefault)
	}
}

func renderTabs() {
	tabWidth, newTabX := tabBarLayout()
	titleLength := tabWidth - utf8.RuneCountInString(closeTabLabel)
	for i, tabID := range tabsOrder {
		style := tcell.StyleDefault.Reverse(CurrentTab.ID == tabID)
		// Pad or cut the title to the exact length
		title := fmt.Sprintf("%-*.*s", titleLength, titleLength, Tabs[tabID].Title)
		x := i * (tabWidth + 1)
		writeString(x, 0, title+closeTabLabel, style)
		writeString(x+tabWidth, 0, "|", tcell.StyleDefault)
	}
	writeString(newTabX, 0, newTabLabel, tcell.StyleDefault)
	fillLineToEnd(newTabX+utf8.RuneCountInString(newTabLabel), 0)
}

// Get the width of a tab, without its separator, and the position of the button for a new
// tab. Tabs shrink when there are many of them, so that the button stays visible.
func tabBarLayout() (int, int) {
	width, _ := screen.Size()
	lastNewTabX := max(width-utf8.RuneCountInString(newTabLabel), 0)
	tabWidth := maxTabWidth
	if len(tabsOrder) > 0 {
		tabWidth = min(tabWidth, lastNewTabX/len(tabsOrder)-1)
	}
	tabWidth = max(tabWidth, utf8.RuneCountInString(closeTabLabel)+1)
	return tabWidth, min(len(tabsOrder)*(tabWidth+1), lastNewTabX)
}

func clickTabBar(x int) {
	tabWidth, newTabX := tabBarLayout()
	if x >= newTabX {
		if x < newTabX+utf8.RuneCountInString(newTabLabel) {
			createNewEmptyTab()
		}
		return
	}
	xInTab := x % (tabWidth + 1)
	if xInTab >= tabWidth-utf8.RuneCountInString(closeTabLabel) && xInTab < tabWidth {
		removeTab(tabsOrder[x/(tabWidth+1)])
	}
}

func renderURLBar() {
	var content []rune
	renderURLBarButtons()
	if urlInputBox.isActive {
		content = urlInputBox.textToDisplay()
		urlInputBox.renderURLBox()
	} else {
		content = []rune(CurrentTab.URI)
		writeString(urlBarX, urlInputBox.Y, string(content), tcell.StyleDefault)
	}
	fillLineToEnd(urlBarX+len(content), urlInputBox.Y)
}

func renderURLBarButtons() {
	x := 0
	for _, button := range urlBarButtons {
		writeString(x, urlInputBox.Y, button.label, tcell.StyleDefault)
		x += utf8.RuneCountInString(button.label)
	}
}

func urlBarButtonsWidth() int {
	width := 0
	for _, button := range urlBarButtons {
		width += utf8.RuneCountInString(button.label)
	}
	return width
}

func resizeURLBar() {
	width, _ := screen.Size()
	urlInputBox.Width = max(width-urlBarX, 1)
}

// Handle a click in the rows above the page
func handleUIClick(x, y int) {
	if y < urlInputBox.Y {
		clickTabBar(x)
	} else if x >= urlBarX {
		clickURL(x)
	} else {
		urlBarFocus(false)
		clickURLBarButton(x)
	}
	renderUI()
	screen.Show()
}

// Like in desktop browsers, the first click selects the whole URL and the next one places
// the cursor.
func clickURL(x int) {
	if !urlInputBox.isActive {
		urlBarFocus(true)
		return
	}
	urlInputBox.selectionOff()
	urlInputBox.textCursor = urlInputBox.xScroll + x - urlInputBox.X
	urlInputBox.limitTextCursor()
}

func clickURLBarButton(x int) {
	right := 0
	for _, button := range urlBarButtons {
		right += utf8.RuneCountInString(button.label)
		if x < right {
			button.click()
			return
		}
	}
}

func historyBack() {
	sendNavigationCommand("/history_back")
}

func historyForward() {
	sendNavigationCommand("/history_forward")
}

func reloadPage() {
	sendNavigationCommand("/reload")
}

func sendNavigationCommand(command string) {
	// The webextension doesn't know about the new tab yet, so it would navigate the previous one
	if isNewEmptyTabActive() {
		return
	}
	sendMessageToWebExtension(command)
}

func urlBarFocusToggle() {
	if urlInputBox.isActive {
		urlBarFocus(false)
	} else {
		urlBarFocus(true)
	}
}

func urlBarFocus(on bool) {
	if !on {
		activeInputBox = nil
		urlInputBox.isActive = false
		urlInputBox.selectionOff()
	} else {
		if activeInputBox != nil {
			activeInputBox.isActive = false
		}
		activeInputBox = &urlInputBox
		urlInputBox.isActive = true
		urlInputBox.xScroll = 0
		urlInputBox.text = []rune(CurrentTab.URI)
		urlInputBox.putCursorAtEnd()
		urlInputBox.selectAll()
	}
}

func overlayPageStatusMessage() {
	_, height := screen.Size()
	writeString(0, height-1, CurrentTab.StatusMessage, tcell.StyleDefault)
}

func overlayCallToSupport() {
	var right int
	var message string
	if viper.GetString("browsh_supporter") == "I have shown my support for Browsh" {
		return
	}
	width, height := screen.Size()
	message = " Unsupported version"
	right = width - len(message)
	writeString(right, height-2, message, tcell.StyleDefault)
	message = "  See brow.sh/donate"
	right = width - len(message)
	writeString(right, height-1, message, tcell.StyleDefault)
}

func reverseCellColour(x, y int) {
	mainRune, combiningRunes, style, _ := screen.GetContent(x, y)
	style = style.Reverse(true)
	screen.SetContent(x, y, mainRune, combiningRunes, style)
}
