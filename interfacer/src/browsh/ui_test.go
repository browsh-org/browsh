package browsh

import (
	"github.com/gdamore/tcell"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("Browser UI", func() {
	const url = "http://example.com/"
	var simulation tcell.SimulationScreen
	var connection *extensionConnection
	var originalScreen tcell.Screen

	mouse := func(x, y int, button tcell.ButtonMask) {
		handleMouseEvent(tcell.NewEventMouse(x, y, button, tcell.ModNone))
	}
	click := func(x, y int) {
		mouse(x, y, tcell.Button1)
		mouse(x, y, tcell.ButtonNone)
	}
	typeRune := func(char rune) {
		handleInputBoxInput(tcell.NewEventKey(tcell.KeyRune, char, tcell.ModNone))
	}
	row := func(y int) string {
		text := ""
		for x := 0; x < 40; x++ {
			char, _, _, _ := simulation.GetContent(x, y)
			text += string(char)
		}
		return text
	}
	line := func() string { return row(1) }
	sentMessages := func() []string {
		messages := []string{}
		for len(connection.messages) > 0 {
			messages = append(messages, <-connection.messages)
		}
		return messages
	}

	BeforeEach(func() {
		originalScreen = screen
		simulation = tcell.NewSimulationScreen("UTF-8")
		Expect(simulation.Init()).To(Succeed())
		simulation.SetSize(40, 10)
		screen = simulation
		connection = &extensionConnection{
			messages: make(chan string, 100),
			closed:   make(chan struct{}),
		}
		currentConnection.Store(connection)
		ResetTabs()
		newTab(1)
		CurrentTab = Tabs[1]
		CurrentTab.URI = url
		CurrentTab.Title = "A title that is long enough"
		resizeURLBar()
		renderUI()
	})

	AfterEach(func() {
		urlBarFocus(false)
		ResetTabs()
		currentConnection.Store(nil)
		screen = originalScreen
	})

	It("should show the buttons and the URL", func() {
		Expect(line()).To(HavePrefix(" ←  →  ↻ " + url + " "))
	})

	It("should navigate with the buttons", func() {
		for x, command := range map[int]string{
			0: "/history_back", 2: "/history_back",
			3: "/history_forward", 5: "/history_forward",
			6: "/reload", 8: "/reload",
		} {
			click(x, 1)
			Expect(sentMessages()).To(Equal([]string{command}))
			Expect(urlInputBox.isActive).To(BeFalse())
		}
	})

	It("should not navigate the previous tab from a new empty tab", func() {
		newTab(-1)
		CurrentTab = Tabs[-1]
		click(1, 1)
		Expect(sentMessages()).To(BeEmpty())
	})

	It("should select the whole URL with the first click", func() {
		click(urlBarX+30, 1)
		Expect(urlInputBox.isActive).To(BeTrue())
		for x := 0; x < 40; x++ {
			_, _, style, _ := simulation.GetContent(x, 1)
			_, _, attributes := style.Decompose()
			isSelected := attributes&tcell.AttrReverse != 0
			Expect(isSelected).To(Equal(x >= urlBarX && x < urlBarX+len(url)))
		}
		typeRune('a')
		Expect(line()).To(HavePrefix(" ←  →  ↻ a  "))
	})

	It("should place the cursor with the second click", func() {
		click(urlBarX, 1)
		click(urlBarX+4, 1)
		typeRune('s')
		Expect(string(urlInputBox.text)).To(Equal("https://example.com/"))
		click(39, 1)
		typeRune('b')
		Expect(string(urlInputBox.text)).To(Equal("https://example.com/b"))
	})

	It("should stop editing when clicking the page or a button", func() {
		for _, position := range [][2]int{{5, 5}, {7, 1}} {
			click(urlBarX, 1)
			typeRune('a')
			click(position[0], position[1])
			Expect(urlInputBox.isActive).To(BeFalse())
			Expect(activeInputBox).To(BeNil())
			Expect(line()).To(ContainSubstring(url))
		}
	})

	It("should keep clicks above the page away from it", func() {
		click(1, 0)
		mouse(urlBarX, 1, tcell.Button1)
		mouse(5, 5, tcell.Button1)
		mouse(5, 5, tcell.ButtonNone)
		Expect(sentMessages()).To(BeEmpty())
	})

	It("should tell the page about a button released above it", func() {
		mouse(5, 5, tcell.Button1)
		mouse(1, 1, tcell.Button1)
		mouse(1, 1, tcell.ButtonNone)
		Expect(sentMessages()).To(HaveLen(3))
		Expect(urlInputBox.isActive).To(BeFalse())
	})

	Describe("Tab bar", func() {
		addTab := func(id int, title string) {
			newTab(id)
			Tabs[id].Title = title
			renderUI()
		}

		It("should show a button to close each tab and one for a new tab", func() {
			Expect(row(0)).To(HavePrefix("A title that is l × | +  "))
			simulation.SetSize(60, 10)
			addTab(2, "Short")
			Expect(row(0)).To(HavePrefix("A title that is l × |Short             "))
		})

		It("should shrink the tabs when they don't fit", func() {
			addTab(2, "Second")
			Expect(row(0)).To(Equal("A title that i × |Second         × | +  "))
			for id := 3; id <= 20; id++ {
				addTab(id, "More")
			}
			Expect(row(0)).To(HaveSuffix(" + "))
			click(38, 0)
			Expect(CurrentTab.ID).To(Equal(-1))
		})

		It("should open a new tab", func() {
			click(22, 0)
			Expect(CurrentTab.ID).To(Equal(-1))
			Expect(tabsOrder).To(Equal([]int{1, -1}))
			Expect(urlInputBox.isActive).To(BeTrue())
			Expect(row(0)).To(ContainSubstring("|New Tab"))
			// The previous page mustn't get clicks in the new tab
			click(5, 5)
			Expect(sentMessages()).To(BeEmpty())
		})

		It("should open several empty tabs", func() {
			simulation.SetSize(80, 10)
			click(22, 0)
			click(43, 0)
			Expect(tabsOrder).To(Equal([]int{1, -1, -2}))
			Expect(CurrentTab.ID).To(Equal(-2))
			click(39, 0)
			Expect(tabsOrder).To(Equal([]int{1, -2}))
			Expect(CurrentTab.ID).To(Equal(-2))
			Expect(sentMessages()).To(BeEmpty())
		})

		It("should load a page in the empty tab its URL was entered in", func() {
			createNewEmptyTab()
			urlInputBox.text = []rune(url)
			handleInputBoxInput(tcell.NewEventKey(tcell.KeyEnter, '\r', tcell.ModNone))
			Expect(sentMessages()).To(ContainElement("/new_tab," + url))
			createNewEmptyTab()
			parseJSONTabState(`{"id": 5, "active": true, "title": "Loaded"}`)
			Expect(tabsOrder).To(Equal([]int{1, 5, -2}))
			Expect(CurrentTab.ID).To(Equal(-2))
			Expect(urlInputBox.isActive).To(BeTrue())
		})

		It("should show the loaded page when its empty tab is the current one", func() {
			createNewEmptyTab()
			createNewEmptyTab()
			urlInputBox.text = []rune(url)
			handleInputBoxInput(tcell.NewEventKey(tcell.KeyEnter, '\r', tcell.ModNone))
			parseJSONTabState(`{"id": 5, "active": true, "title": "Loaded"}`)
			Expect(tabsOrder).To(Equal([]int{1, -1, 5}))
			Expect(CurrentTab.ID).To(Equal(5))
		})

		It("should keep an empty tab when a page opens a tab by itself", func() {
			createNewEmptyTab()
			parseJSONTabState(`{"id": 5, "active": true, "title": "Popup"}`)
			Expect(tabsOrder).To(Equal([]int{1, -1, 5}))
			Expect(CurrentTab.ID).To(Equal(-1))
		})

		It("should close the current tab", func() {
			addTab(2, "Second")
			click(14, 0)
			Expect(tabsOrder).To(Equal([]int{2}))
			Expect(CurrentTab.ID).To(Equal(2))
			Expect(sentMessages()).To(Equal([]string{"/remove_tab,1", "/switch_to_tab,2"}))
			Expect(row(0)).To(HavePrefix("Second            × | +  "))
		})

		It("should close another tab without leaving the current one", func() {
			addTab(2, "Second")
			click(32, 0)
			Expect(tabsOrder).To(Equal([]int{1}))
			Expect(CurrentTab.ID).To(Equal(1))
			Expect(sentMessages()).To(Equal([]string{"/remove_tab,2"}))
		})

		It("should stop editing the URL when closing a new tab", func() {
			createNewEmptyTab()
			renderUI()
			click(32, 0)
			Expect(CurrentTab.ID).To(Equal(1))
			Expect(urlInputBox.isActive).To(BeFalse())
			Expect(line()).To(ContainSubstring(url))
		})
	})
})
