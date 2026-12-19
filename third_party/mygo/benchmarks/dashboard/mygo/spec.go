// This file is a port of gui-bench's apps/shared/dashboard.rs and
// apps/shared/cli.rs (https://github.com/zortax/gui-bench, Apache-2.0): the
// geometry, colors, texts and data that every app of the dashboard
// comparison draws, so that MyGo's apps show the same pixels as the others.
// Measures are DIPs, colors 0xrrggbb. See dashboard.rs for what each part
// looks like; the comments here say where a value goes. MyGo's app before
// 1.0 (../mygo-old) links this same file.

package main

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// The window's content size.
const windowW, windowH = 1280, 800

// Geometry.
const (
	sidebarWidth   = 240
	topbarHeight   = 64 // its 1 px bottom border included
	contentPadding = 24
	gap            = 16
	cardRadius     = 12
	cardPadding    = 20

	logoSize   = 28
	logoRadius = 8
	navX       = 12
	navWidth   = 216
	navTop     = 80
	navHeight  = 40
	navStride  = 44
	navRadius  = 8
	navIcon    = 16
	badgeItem  = 6
	badgeCount = 3
	userRuleY  = 720
	userAvatar = 32

	topbarTitleX = 264
	searchX      = 676
	searchWidth  = 280
	controlH     = 36
	exportX      = 1100
	exportWidth  = 96
	topAvatarX   = 1220

	kpiCount      = 4
	kpiHeight     = 112
	kpiWidth      = 236
	sparkBars     = 12
	sparkBarWidth = 6
	sparkStep     = 9

	row2Height   = 320
	chartWidth   = 640
	filtersWidth = 336

	segmentWidth  = 64
	segmentHeight = 28
	plotX         = 284
	plotTop       = 288
	plotBottom    = 516
	chartBars     = 24
	chartSlot     = 25

	checkTop    = 272
	checkStride = 32
	checkX      = 940
	checkSize   = 18
	compareY    = 412
	switchX     = 1196
	switchY     = 415
	switchW     = 40
	switchH     = 22
	buttonsY    = 480
	buttonWidth = 100
	resetX      = 1024
	applyX      = 1136

	tableTop          = 552
	tableHeaderHeight = 44
	orderRowHeight    = 52
	colOrder          = 24
	colCustomer       = 140
	colStatus         = 440
	colProgress       = 600
	colAmountEnd      = 968
	progressWidth     = 120
	progressHeight    = 6
	avatar            = 28
	sortColumn        = 4
	sortX             = 848
	sortWidth         = 120

	liveX           = 976
	liveY           = 21
	liveIntervalMs  = 100
	spinnerX        = 1040
	spinnerSize     = 24
	spinnerRadius   = 6
	spinnerPeriodMs = 1000

	menuX          = 1100
	menuY          = 54
	menuWidth      = 160
	menuPadding    = 4
	menuItemHeight = 36

	messageGap      = 12
	messagePadY     = 16
	messagePadX     = 20
	messageAvatar   = 36
	messageTextX    = 68
	messageLine     = 20
	emptyTop        = 72
	listRowsTop     = 44
	fontSize        = 14
	titleFont       = 16
	chromeElements  = 228
	orderElements   = 11
	messagesItem    = badgeItem
	defaultRowCount = 100
)

// gridLines are the window y of the plot's grid lines.
var gridLines = [4]float32{300, 354, 408, 462}

var columns = [5]string{"ORDER", "CUSTOMER", "STATUS", "PROGRESS", "AMOUNT"}

// shadowSpec is a drop shadow: offset, blur, and color at alpha.
type shadowSpec struct {
	x, y, blur float32
	color      uint32
	alpha      float32
}

var (
	shadowCard  = shadowSpec{0, 4, 12, colShadow, 0.10}
	shadowSmall = shadowSpec{0, 1, 3, colShadow, 0.25}
)

// Colors.
const (
	colPageBG = 0xf3f4f6
	colCardBG = 0xffffff
	colText   = 0x111827
	colMuted  = 0x6b7280
	colRule   = 0xe5e7eb
	colShadow = 0x111827

	colSidebarBG    = 0x111827
	colSidebarText  = 0xd1d5db
	colSidebarMuted = 0x9ca3af
	colSidebarRule  = 0x1f2937
	colNavActive    = 0x1f2937
	colNavHover     = 0x374151
	colNavIcon      = 0x4b5563
	colNavIconOn    = 0x818cf8
	colLogo         = 0x6366f1
	colBadgeBG      = 0xef4444

	colTopbarBG     = 0xffffff
	colInputBG      = 0xf9fafb
	colInputBorder  = 0xd1d5db
	colPrimary      = 0x4f46e5
	colPrimaryText  = 0xffffff
	colSecondaryBG  = 0xffffff
	colSecondaryBdr = 0xd1d5db
	colUser         = 0xf59e0b

	colSpark    = 0xc7d2fe
	colUpBG     = 0xdcfce7
	colUpText   = 0x166534
	colDownBG   = 0xfee2e2
	colDownText = 0x991b1b

	colSegmentTrack = 0xf3f4f6
	colGrid         = 0xeef0f3
	colBar          = 0x6366f1
	colBarPrevious  = 0xc7d2fe
	colSwitchOff    = 0xd1d5db

	colTableHeaderBG = 0xf9fafb
	colRowRule       = 0xf3f4f6
	colRowHover      = 0xeef2ff
	colTrack         = 0xe5e7eb
	colMenuHover     = 0xf3f4f6
)

var avatarColors = [8]uint32{0xf87171, 0xfb923c, 0xfbbf24, 0x34d399, 0x22d3ee, 0x60a5fa, 0xa78bfa, 0xf472b6}

// Texts.
const (
	appName           = "Acme Analytics"
	userName          = "Ada Lovelace"
	userRole          = "Admin"
	userInitials      = "AL"
	searchPlaceholder = "Search customers"
	exportLabel       = "Export"
	chartTitle        = "Revenue"
	filtersTitle      = "Filters"
	compareLabel      = "Compare to previous period"
	resetLabel        = "Reset"
	applyLabel        = "Apply"
	liveLabel         = "Live updates"
	emptyLabel        = "Nothing here yet"
)

var menuItems = [3]string{"Export CSV", "Export PDF", "Print"}

var navItems = [9]string{"Overview", "Orders", "Customers", "Products", "Analytics", "Reports", "Messages", "Settings", "Help"}

var segments = [3]string{"Day", "Week", "Month"}

// page is what the content shows; the active nav item picks it.
type page int

const (
	pageOverview page = iota
	pageMessages
	pageEmpty
)

func pageOf(item int) page {
	switch item {
	case 0:
		return pageOverview
	case messagesItem:
		return pageMessages
	}
	return pageEmpty
}

// kpi is one metric card.
type kpi struct {
	label, value, delta string
	up                  bool
	spark               [sparkBars]float32
}

var kpis = [kpiCount]kpi{
	{"Total revenue", "$84,254", "+12.4%", true, [12]float32{14, 18, 16, 22, 20, 26, 24, 30, 28, 34, 38, 44}},
	{"Active users", "2,431", "+4.1%", true, [12]float32{20, 22, 18, 24, 26, 22, 28, 30, 26, 32, 30, 34}},
	{"Conversion", "3.28%", "-0.6%", false, [12]float32{36, 34, 38, 30, 32, 28, 30, 24, 26, 22, 20, 18}},
	{"Avg. order", "$94.12", "+1.9%", true, [12]float32{24, 26, 22, 28, 24, 30, 28, 26, 32, 30, 34, 32}},
}

// kpiValue is the value of metric card k at live tick tick; tick 0 is the
// startup value.
func kpiValue(k int, tick uint64) string {
	if tick == 0 {
		return kpis[k].value
	}
	step := (tick*37 + uint64(k)*11) % 97
	switch k {
	case 0:
		return "$" + thousands(84_000+step*13)
	case 1:
		return thousands(2_400 + step)
	case 2:
		return fmt.Sprintf("%d.%02d%%", 3, step)
	}
	return fmt.Sprintf("$%d.%02d", 90+step%9, step)
}

func thousands(v uint64) string {
	t := strconv.FormatUint(v, 10)
	for at := len(t) - 3; at > 0; at -= 3 {
		t = t[:at] + "," + t[at:]
	}
	return t
}

// barHeight is the height of chart bar i of series s: 40 to 216.
func barHeight(s, i int) float32 {
	wave := [12]int{0, 22, 48, 70, 88, 96, 90, 74, 52, 30, 12, 4}
	base := float32(wave[(i+s*3)%len(wave)])
	jitter := float32((i*37 + s*53) % 41)
	return 40 + base + jitter + 20*float32(s)
}

// previousHeight is the height of bar i of the previous period of series s.
func previousHeight(s, i int) float32 {
	h := barHeight(s, (i+5)%chartBars) * 0.8
	return float32(int(h + 0.5))
}

// status is an order's status.
type status int

const (
	paid status = iota
	refunded
	shipped
	pending
)

// statusAll is every status, in the order of the filter check boxes.
var statusAll = [4]status{paid, pending, shipped, refunded}

func (s status) label() string {
	return [...]string{"Paid", "Refunded", "Shipped", "Pending"}[s]
}

// colors are the pill's background and text.
func (s status) colors() (bg, fg uint32) {
	switch s {
	case paid:
		return 0xdcfce7, 0x166534
	case refunded:
		return 0xfee2e2, 0x991b1b
	case shipped:
		return 0xdbeafe, 0x1e40af
	}
	return 0xfef3c7, 0x92400e
}

// filterRow is the status's index in statusAll.
func (s status) filterRow() int { return slices.Index(statusAll[:], s) }

var firstNames = [16]string{"Olivia", "Liam", "Emma", "Noah", "Ava", "Elias", "Mia", "Lucas", "Sofia", "Mateo", "Clara", "Jonas", "Lea", "Felix", "Hanna", "Theo"}
var lastNames = [13]string{"Schmidt", "Garcia", "Nguyen", "Okafor", "Rossi", "Kowalski", "Silva", "Tanaka", "Dubois", "Moreau", "Larsen", "Novak", "Petrov"}

// order is one order of the table.
type order struct {
	number   int
	customer string
	initials string
	avatar   uint32
	status   status
	progress int // percent
	cents    uint64
}

func (o order) amount() string {
	return fmt.Sprintf("$%s.%02d", thousands(o.cents/100), o.cents%100)
}

func (o order) numberText() string { return "#" + strconv.Itoa(o.number) }

// orderAt is order i of the table. Order 1 is refunded.
func orderAt(i int) order {
	first := firstNames[(i*7)%len(firstNames)]
	last := lastNames[(i*5+i/3)%len(lastNames)]
	return order{
		number:   10200 + i,
		customer: first + " " + last,
		initials: first[:1] + last[:1],
		avatar:   avatarColors[(i*5)%len(avatarColors)],
		status:   [4]status{paid, refunded, shipped, pending}[i%4],
		progress: (i * 37) % 101,
		cents:    centsOf(i),
	}
}

func centsOf(i int) uint64 { return (uint64(i)*7919)%500_000 + 1_000 }

// listOrder is the order indices of the list's rows: by amount, largest
// first, when sorted, stable.
func listOrder(count int, sorted bool) []int32 {
	idx := make([]int32, count)
	for i := range idx {
		idx[i] = int32(i)
	}
	if sorted {
		slices.SortStableFunc(idx, func(a, b int32) int {
			ca, cb := centsOf(int(a)), centsOf(int(b))
			switch {
			case ca > cb:
				return -1
			case ca < cb:
				return 1
			}
			return 0
		})
	}
	return idx
}

func ordersOf(count int) []order {
	out := make([]order, count)
	for i := range out {
		out[i] = orderAt(i)
	}
	return out
}

// visible reports whether an order passes the status filter (shown[k] for
// statusAll[k]) and the search, which matches the customer without regard
// to case.
func visible(o order, shown [4]bool, search string) bool {
	return shown[o.status.filterRow()] &&
		(search == "" || strings.Contains(strings.ToLower(o.customer), strings.ToLower(search)))
}

// arranged sorts orders by amount, largest first, when sorted, stable.
func arranged(orders []order, sorted bool) []order {
	if sorted {
		slices.SortStableFunc(orders, func(a, b order) int {
			switch {
			case a.cents > b.cents:
				return -1
			case a.cents < b.cents:
				return 1
			}
			return 0
		})
	}
	return orders
}

var sentences = [12]string{
	"The export for last quarter is ready and I attached the summary to the ticket.",
	"Could you take another look at the numbers for the northern region before the call?",
	"We shipped the fix this morning.",
	"Refunds are up a little this week, mostly from one campaign that ran with the wrong price.",
	"Thanks, that works for me.",
	"I moved the review to Thursday so that everyone from the warehouse team can join us.",
	"The new dashboard loads much faster on the old laptops, which the support team noticed at once.",
	"Please confirm the address.",
	"Two orders are still waiting for the customs papers and should go out early next week.",
	"Let me know if anything is missing.",
	"Conversion went down after the redesign of the checkout, so we are testing the old layout again.",
	"Great work on the launch!",
}

// message is one message of the feed.
type message struct {
	author, initials string
	avatar           uint32
	time, body       string
}

func messageAt(i int) message {
	first := firstNames[(i*3+1)%len(firstNames)]
	last := lastNames[(i*7+2)%len(lastNames)]
	var body []string
	for k := 0; k <= i%3; k++ {
		body = append(body, sentences[(i*5+k*7)%len(sentences)])
	}
	return message{
		author:   first + " " + last,
		initials: first[:1] + last[:1],
		avatar:   avatarColors[(i*3)%len(avatarColors)],
		time:     fmt.Sprintf("%02d:%02d", 8+(i/6)%10, (i*7)%60),
		body:     strings.Join(body, " "),
	}
}

func messagesOf(count int) []message {
	out := make([]message, count)
	for i := range out {
		out[i] = messageAt(i)
	}
	return out
}

// scenario is what the command line asks for: the app or the list, with
// rows orders (and as many messages).
type scenario struct {
	list bool
	rows int
}

func (s scenario) title() string {
	if s.list {
		return "gui-bench list"
	}
	return "gui-bench app"
}

// parseArgs reads --scenario app|list and --rows N, as gui-bench's apps
// do. A pair "-Name value" with one dash is an argument of AppKit's (as the
// runner's -_NS_4445425547 NO), which it skips.
func parseArgs(args []string) (scenario, error) {
	sc := scenario{rows: defaultRowCount}
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, inline := strings.Cut(a, "=")
		next := func() (string, error) {
			if inline {
				return value, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s needs a value", name)
			}
			i++
			return args[i], nil
		}
		switch {
		case name == "--scenario":
			v, err := next()
			if err != nil {
				return sc, err
			}
			switch v {
			case "app":
				sc.list = false
			case "list":
				sc.list = true
			default:
				return sc, fmt.Errorf("unknown scenario %q", v)
			}
		case name == "--rows":
			v, err := next()
			if err != nil {
				return sc, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return sc, fmt.Errorf("--rows takes a whole number, got %q", v)
			}
			sc.rows = n
		case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--"):
			i++
		default:
			return sc, fmt.Errorf("unknown argument %q", a)
		}
	}
	return sc, nil
}

func scenarioFromArgs(name string) scenario {
	sc, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\nusage: %s [--scenario app|list] [--rows N]\n", name, err, name)
		os.Exit(2)
	}
	return sc
}
