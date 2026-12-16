package browsh

import (
	"encoding/json"
	"fmt"
)

// Tabs is a map of all tab data
var Tabs = make(map[int]*tab)

// CurrentTab is the currently active tab in the TTY browser
var CurrentTab *tab

// Slice of the order in which tabs appear in the tab bar
var tabsOrder []int

// There can be a race condition between the webext sending a tab state update and the
// the tab being deleted, so we need to keep track of all deleted IDs
var tabsDeleted []int

// New empty tabs only exist here and not in the browser, so they have negative IDs to tell
// them apart. This is the ID of the last one.
var lastEmptyTabID int

// A single tab synced from the browser
type tab struct {
	ID            int    `json:"id"`
	Active        bool   `json:"active"`
	Title         string `json:"title"`
	URI           string `json:"uri"`
	PageState     string `json:"page_state"`
	StatusMessage string `json:"status_message"`
	frame         frame
	// Whether this is an empty tab, whose URL the browser is opening in a real tab
	isOpening bool
}

func ResetTabs() {
	Tabs = make(map[int]*tab)
	CurrentTab = nil
	tabsOrder = nil
	tabsDeleted = nil
	lastEmptyTabID = 0
}

func ensureTabExists(id int) {
	if isTabPresent(id) {
		return
	}
	newTab(id)
	for _, emptyID := range tabsOrder {
		if Tabs[emptyID].isOpening {
			replaceEmptyTab(emptyID, id)
			return
		}
	}
}

// Put a tab that was just added in the place of the empty tab it was opened from
func replaceEmptyTab(emptyID, id int) {
	removeTabIDfromTabsOrder(id)
	for i := range tabsOrder {
		if tabsOrder[i] == emptyID {
			tabsOrder[i] = id
		}
	}
	if CurrentTab.ID == emptyID {
		CurrentTab = Tabs[id]
	}
	delete(Tabs, emptyID)
}

func isTabPresent(id int) bool {
	_, ok := Tabs[id]
	return ok
}

func newTab(id int) {
	tabsOrder = append(tabsOrder, id)
	Tabs[id] = &tab{
		ID: id,
		frame: frame{
			xScroll: 0,
			yScroll: 0,
		},
	}
}

func removeTab(id int) {
	if len(Tabs) == 1 {
		quitBrowsh()
	}
	tabsDeleted = append(tabsDeleted, id)
	if id >= 0 {
		sendMessageToWebExtension(fmt.Sprintf("/remove_tab,%d", id))
	}
	if CurrentTab.ID == id {
		urlBarFocus(false)
		nextTab()
	}
	removeTabIDfromTabsOrder(id)
	delete(Tabs, id)
	renderUI()
	renderCurrentTabWindow()
}

// A bit complicated! Just want to remove an integer from a slice whilst retaining
// order :/
func removeTabIDfromTabsOrder(id int) {
	for i := 0; i < len(tabsOrder); i++ {
		if tabsOrder[i] == id {
			tabsOrder = append(tabsOrder[:i], tabsOrder[i+1:]...)
		}
	}
}

// Creating a new tab in the browser without a URI means it won't register with the
// web extension, which means that, come the moment when we actually have a URI for the new
// tab then we can't talk to it to tell it navigate. So we need to only create a real new
// tab when we actually have a URL.
func createNewEmptyTab() {
	lastEmptyTabID--
	newTab(lastEmptyTabID)
	tab := Tabs[lastEmptyTabID]
	tab.Title = "New Tab"
	tab.URI = ""
	tab.Active = true
	CurrentTab = tab
	CurrentTab.frame.resetCells()
	renderUI()
	urlBarFocus(true)
	renderCurrentTabWindow()
}

func isNewEmptyTabActive() bool {
	return CurrentTab != nil && CurrentTab.ID < 0
}

func nextTab() {
	for i := 0; i < len(tabsOrder); i++ {
		if tabsOrder[i] == CurrentTab.ID {
			if i+1 == len(tabsOrder) {
				i = 0
			} else {
				i++
			}
			if tabsOrder[i] >= 0 {
				sendMessageToWebExtension(fmt.Sprintf("/switch_to_tab,%d", tabsOrder[i]))
			}
			CurrentTab = Tabs[tabsOrder[i]]
			renderUI()
			renderCurrentTabWindow()
			break
		}
	}
}

func isTabPreviouslyDeleted(id int) bool {
	for i := 0; i < len(tabsDeleted); i++ {
		if tabsDeleted[i] == id {
			return true
		}
	}
	return false
}

func parseJSONTabState(jsonString string) {
	var incoming tab
	jsonBytes := []byte(jsonString)
	if err := json.Unmarshal(jsonBytes, &incoming); err != nil {
		Shutdown(err)
	}
	if isTabPreviouslyDeleted(incoming.ID) {
		return
	}
	ensureTabExists(incoming.ID)
	if incoming.Active && !isNewEmptyTabActive() {
		CurrentTab = Tabs[incoming.ID]
	}
	Tabs[incoming.ID].handleStateChange(&incoming)
}

func (t *tab) handleStateChange(incoming *tab) {
	if t.PageState != incoming.PageState {
		// TODO: Take the browser's scroll events as lead
		if incoming.PageState == "page_init" {
			t.frame.yScroll = 0
		}
	}

	// TODO: What's the idiomatic Golang way to do this?
	t.Title = incoming.Title
	t.URI = incoming.URI
	t.PageState = incoming.PageState
	t.StatusMessage = incoming.StatusMessage
}
