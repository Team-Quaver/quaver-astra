package i18n

import (
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

// ListType chooses a conjunction, alternatives, or a list of already formatted units.
type ListType uint8

const (
	ListAnd ListType = iota
	ListOr
	ListUnit
)

// ListStyle chooses full, abbreviated, or minimal list punctuation and words.
type ListStyle uint8

const (
	ListLong ListStyle = iota
	ListShort
	ListNarrow
)

// ListOptions defaults to a long conjunction, as Intl.ListFormat does.
type ListOptions struct {
	Type  ListType
	Style ListStyle
}

// FormatList joins items in locale's way; invalid options panic, even for no items.
func FormatList(locale string, items []string, o ListOptions) string {
	return NewListFormatter(locale, o).Format(items)
}

// ListFormatter is immutable and safe for concurrent use; only its users link list data.
type ListFormatter struct {
	patterns [4]listPattern
	lang     string
}

type listPattern struct{ before, between, after string }

type listFormatterKey struct {
	locale int
	o      ListOptions
}

var listFormatters struct {
	mu sync.RWMutex
	m  map[listFormatterKey]*ListFormatter
}

// NewListFormatter returns a formatter for locale and o; unknown types or styles panic.
func NewListFormatter(locale string, o ListOptions) *ListFormatter {
	if o.Type > ListUnit || o.Style > ListNarrow {
		panic("i18n: unknown list type or style")
	}
	index := keyOf(locale).data
	key := listFormatterKey{index, o}
	listFormatters.mu.RLock()
	f := listFormatters.m[key]
	listFormatters.mu.RUnlock()
	if f != nil {
		return f
	}
	lang, _, _ := strings.Cut(tables.locales[index], "-")
	f = &ListFormatter{lang: lang}
	data := listOf(index)
	base := (int(o.Type)*3 + int(o.Style)) * 4
	for i := range f.patterns {
		before, rest, _ := strings.Cut(data[base+i], "{0}")
		between, after, _ := strings.Cut(rest, "{1}")
		f.patterns[i] = listPattern{before, between, after}
	}
	listFormatters.mu.Lock()
	if listFormatters.m == nil || len(listFormatters.m) >= 512 {
		listFormatters.m = map[listFormatterKey]*ListFormatter{}
	}
	listFormatters.m[key] = f
	listFormatters.mu.Unlock()
	return f
}

// Format preserves items verbatim and in order, returning "" for no items.
func (f *ListFormatter) Format(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		p := f.ending(f.patterns[0], items[1])
		return p.before + items[0] + p.between + items[1] + p.after
	}
	start, middle := f.patterns[1], f.patterns[2]
	end := f.ending(f.patterns[3], items[len(items)-1])
	n := len(start.before) + len(start.between) + len(start.after) +
		(len(items)-3)*(len(middle.before)+len(middle.between)+len(middle.after)) +
		len(end.before) + len(end.between) + len(end.after)
	for _, item := range items {
		n += len(item)
	}
	var b strings.Builder
	b.Grow(n)
	// Expand the nested patterns without repeatedly copying the accumulated list.
	b.WriteString(end.before)
	for range len(items) - 3 {
		b.WriteString(middle.before)
	}
	b.WriteString(start.before)
	b.WriteString(items[0])
	b.WriteString(start.between)
	b.WriteString(items[1])
	b.WriteString(start.after)
	for _, item := range items[2 : len(items)-1] {
		b.WriteString(middle.between)
		b.WriteString(item)
		b.WriteString(middle.after)
	}
	b.WriteString(end.between)
	b.WriteString(items[len(items)-1])
	b.WriteString(end.after)
	return b.String()
}

// ICU changes only these exact pair/end patterns, including when a unit list uses one.
func (f *ListFormatter) ending(p listPattern, next string) listPattern {
	if next == "" || p.before != "" || p.after != "" {
		return p
	}
	switch f.lang {
	case "es":
		first := next[0] | 0x20
		switch p.between {
		case " y ":
			if first == 'i' || first == 'h' && len(next) > 1 && next[1]|0x20 == 'i' &&
				(len(next) == 2 || next[2]|0x20 != 'a' && next[2]|0x20 != 'e') {
				p.between = " e "
			}
		case " o ":
			if first == 'o' || next[0] == '8' || first == 'h' && len(next) > 1 && next[1]|0x20 == 'o' ||
				strings.HasPrefix(next, "11") && (len(next) == 2 || next[2] == ' ') {
				p.between = " u "
			}
		}
	case "he":
		if p.between == " ו" {
			r, _ := utf8.DecodeRuneInString(next)
			if !unicode.Is(unicode.Hebrew, r) {
				p.between = " ו-"
			}
		}
	}
	return p
}

type listLocale [listSlotCount]string

var listTables struct {
	once            sync.Once
	starts, records string
}

var listLocales [fmtLocaleCount]atomic.Pointer[listLocale]

func listOf(index int) *listLocale {
	if l := listLocales[index].Load(); l != nil {
		return l
	}
	listTables.once.Do(func() {
		t := unpack(fmtPackedList, packedListStartsLen, packedListRecordsLen)
		listTables.starts, listTables.records = t[0], t[1]
	})
	l := new(listLocale)
	fillRecords(index, listTables.starts, listTables.records, 0, l[:])
	if !listLocales[index].CompareAndSwap(nil, l) {
		return listLocales[index].Load()
	}
	return l
}
