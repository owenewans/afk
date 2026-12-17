package tui

import (
	"slices"
	"sync"
	"unsafe"
)

// sameStr checks string equality in O(1) when both strings share backing memory.
func sameStr(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	if unsafe.StringData(a) == unsafe.StringData(b) {
		return true
	}
	return a == b
}

type cachedKid struct {
	valid    bool
	kind     kind
	text     string
	outDone  bool
	outLen   int
	outFirst *string
	cmdLines []string // wrapped command lines for kBash while k.out == nil
	lines    []string // full static lines once complete
}

type cachedItem struct {
	valid      bool
	kind       kind
	text       string
	fade       int
	start      int64
	secs       float64
	reveal     int
	lines      []string
	kids       []cachedKid
	prefixKids int      // number of completed leading kids in workPrefix
	workPrefix []string // concatenated lines of kids[:prefixKids]
	fullKidsN  int      // cached total line count across all completed kids
	allDone    bool     // true when all kids in workPrefix == len(kids) and none are running
}

type renderCache struct {
	mu      sync.Mutex
	w       int
	th      Theme
	cellW   int
	cellH   int
	picRev  int
	picLoad int
	items   []cachedItem
}

func newRenderCache() *renderCache {
	return &renderCache{}
}

func (m Model) loadedPicsCount() int {
	n := 0
	for _, p := range m.pics {
		if p.img != nil {
			n++
		}
	}
	return n
}

func (m Model) syncCacheLocked(rc *renderCache) {
	pl := m.loadedPicsCount()
	if rc.w != m.w || rc.th != m.th || rc.cellW != m.cellW || rc.cellH != m.cellH || rc.picRev != m.picRev || rc.picLoad != pl {
		rc.w = m.w
		rc.th = m.th
		rc.cellW = m.cellW
		rc.cellH = m.cellH
		rc.picRev = m.picRev
		rc.picLoad = pl
		clear(rc.items)
		rc.items = rc.items[:0]
	}
	if len(rc.items) < len(m.items) {
		rc.items = append(rc.items, make([]cachedItem, len(m.items)-len(rc.items))...)
	} else if len(rc.items) > len(m.items) {
		clear(rc.items[len(m.items):])
		rc.items = rc.items[:len(m.items)]
	}
}

func (m Model) cachedKidLinesLocked(ks *cachedKid, k item) ([]string, bool) {
	if k.kind == kBash && k.out == nil {
		if !ks.valid || ks.kind != kBash || ks.outDone || !sameStr(ks.text, k.text) {
			*ks = cachedKid{
				valid:    true,
				kind:     kBash,
				text:     k.text,
				outDone:  false,
				cmdLines: m.bashCmdLines(k.text),
			}
		}
		out := make([]string, len(ks.cmdLines)+1)
		copy(out, ks.cmdLines)
		out[len(ks.cmdLines)] = "     " + m.shimmer("running")
		return out, false
	}

	outDone := k.out != nil
	outLen := len(k.out)
	var outFirst *string
	if outLen > 0 {
		outFirst = &k.out[0]
	}
	if ks.valid && ks.kind == k.kind && sameStr(ks.text, k.text) && ks.outDone == outDone && ks.outLen == outLen && ks.outFirst == outFirst {
		return ks.lines, true
	}
	lines := m.kidLines(k)
	*ks = cachedKid{
		valid:    true,
		kind:     k.kind,
		text:     k.text,
		outDone:  outDone,
		outLen:   outLen,
		outFirst: outFirst,
		lines:    lines,
	}
	return lines, true
}

func (m Model) syncWorkSlotLocked(slot *cachedItem, it item) {
	if !slot.valid || slot.kind != kWork || slot.start != it.start {
		*slot = cachedItem{valid: true, kind: kWork, start: it.start}
	}
	if len(slot.kids) < len(it.kids) {
		slot.kids = append(slot.kids, make([]cachedKid, len(it.kids)-len(slot.kids))...)
		slot.allDone = false
	} else if len(slot.kids) > len(it.kids) {
		clear(slot.kids[len(it.kids):])
		slot.kids = slot.kids[:len(it.kids)]
		slot.prefixKids = 0
		slot.workPrefix = slot.workPrefix[:0]
		slot.allDone = false
	}

	// Verify existing prefix kids remain valid; truncate prefix at first mismatch.
	for j := 0; j < slot.prefixKids; j++ {
		k := it.kids[j]
		ks := &slot.kids[j]
		outDone := k.out != nil
		outLen := len(k.out)
		var outFirst *string
		if outLen > 0 {
			outFirst = &k.out[0]
		}
		if !ks.valid || ks.kind != k.kind || !sameStr(ks.text, k.text) || ks.outDone != outDone || ks.outLen != outLen || ks.outFirst != outFirst || (k.kind == kBash && !outDone) {
			slot.prefixKids = 0
			slot.workPrefix = slot.workPrefix[:0]
			slot.allDone = false
			break
		}
	}

	// Extend static prefix through all leading completed kids except a actively-mutating tail if running.
	allStatic := true
	total := len(slot.workPrefix)
	for j := slot.prefixKids; j < len(it.kids); j++ {
		kl, static := m.cachedKidLinesLocked(&slot.kids[j], it.kids[j])
		total += len(kl)
		// Fold into workPrefix if static and before the last kid (so streaming last kid doesn't rebuild prefix),
		// or if it's the last kid and static too!
		if static && allStatic && j < len(it.kids)-1 {
			slot.workPrefix = append(slot.workPrefix, kl...)
			slot.prefixKids = j + 1
		} else if !static {
			allStatic = false
		}
	}
	if allStatic && slot.prefixKids == len(it.kids)-1 && len(it.kids) > 0 {
		// Last kid is also static: keep it in kids[last].lines so if it's kThinking still receiving deltas,
		// we don't duplicate workPrefix when it grows on the next token; when the turn finishes, it's O(1) either way.
	}
	slot.fullKidsN = total
	slot.allDone = allStatic
}

func (m Model) cachedWorkLinesLocked(slot *cachedItem, it item, limit int) []string {
	if limit <= 0 || len(it.kids) == 0 {
		return nil
	}
	m.syncWorkSlotLocked(slot, it)
	if len(slot.workPrefix) >= limit {
		return slot.workPrefix[:limit]
	}
	want := min(limit, slot.fullKidsN)
	out := make([]string, 0, want)
	if len(slot.workPrefix) > 0 {
		take := min(want, len(slot.workPrefix))
		out = append(out, slot.workPrefix[:take]...)
	}
	for j := slot.prefixKids; j < len(it.kids) && len(out) < want; j++ {
		kl, _ := m.cachedKidLinesLocked(&slot.kids[j], it.kids[j])
		rem := want - len(out)
		if len(kl) > rem {
			out = append(out, kl[:rem]...)
			break
		}
		out = append(out, kl...)
	}
	return out
}

// itemLinesRef returns the rendered lines of item i, using m.rc when available.
// Callers must not mutate the returned slice elements in place.
func (m Model) itemLinesRef(i int) []string {
	if m.rc == nil {
		return m.renderItemLinesUncached(i)
	}
	it := m.items[i]
	// Animated user message slide-in is ephemeral (9 ticks): skip cache.
	if it.kind == kUser && i == m.freshIdx && m.fresh > 0 {
		return m.renderItemLinesUncached(i)
	}

	m.rc.mu.Lock()
	defer m.rc.mu.Unlock()
	m.syncCacheLocked(m.rc)
	slot := &m.rc.items[i]

	switch it.kind {
	case kUser, kNotice, kError:
		if slot.valid && slot.kind == it.kind && sameStr(slot.text, it.text) {
			return slot.lines
		}
		lines := m.renderItemLinesUncached(i)
		*slot = cachedItem{valid: true, kind: it.kind, text: it.text, lines: lines}
		return lines

	case kAssistant:
		fade := 0
		if m.running && i == len(m.items)-1 {
			fade = 12
		}
		if slot.valid && slot.kind == kAssistant && slot.fade == fade && sameStr(slot.text, it.text) {
			return slot.lines
		}
		lines := m.renderItemLinesUncached(i)
		*slot = cachedItem{valid: true, kind: kAssistant, text: it.text, fade: fade, lines: lines}
		return lines

	case kWork:
		live := m.running && i == m.workIdx
		if !live && m.reveal <= 0 {
			if slot.valid && slot.kind == kWork && slot.start == it.start && slot.reveal == 0 && slot.secs == it.secs && len(slot.lines) == 2 {
				return slot.lines
			}
		}
		var head string
		if live {
			head = " " + m.shimmer("working")
		} else {
			head = " " + m.st.dim.Render("worked "+dur(it.secs))
		}
		if m.reveal <= 0 {
			out := []string{"", head}
			if !live {
				slot.valid, slot.kind, slot.start, slot.secs, slot.reveal, slot.lines = true, kWork, it.start, it.secs, 0, out
			}
			return out
		}
		if !live && slot.valid && slot.kind == kWork && slot.start == it.start && slot.allDone && slot.reveal == m.reveal && slot.secs == it.secs && len(slot.lines) > 0 {
			return slot.lines
		}
		wl := m.cachedWorkLinesLocked(slot, it, m.reveal)
		out := make([]string, 2+len(wl))
		out[0] = ""
		out[1] = head
		copy(out[2:], wl)
		if !live && slot.allDone {
			slot.secs = it.secs
			slot.reveal = m.reveal
			slot.lines = out
		} else {
			slot.lines = nil
		}
		return out
	}
	return nil
}

func (m Model) cachedKidLineMax() int {
	if m.rc == nil {
		n := 0
		for _, it := range m.items {
			if it.kind == kWork {
				n = max(n, len(m.workLines(it, revealAll)))
			}
		}
		return n
	}
	m.rc.mu.Lock()
	defer m.rc.mu.Unlock()
	m.syncCacheLocked(m.rc)
	n := 0
	for i, it := range m.items {
		if it.kind == kWork {
			slot := &m.rc.items[i]
			m.syncWorkSlotLocked(slot, it)
			n = max(n, slot.fullKidsN)
		}
	}
	return n
}

func cloneLines(s []string) []string {
	return slices.Clone(s)
}
