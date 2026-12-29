package core

// NewSelector returns is, which reports whether source gives key, as Solid's createSelector does. A computation that calls is subscribes to its key alone, so when source moves from a to b only the readers of a and b run again, however many rows ask: a list's selected row. source is tracked; its value is compared with ==.
func NewSelector[K comparable](cx *Scope, source func() K) (is func(key K) bool) {
	return newSelector(cx, source).is
}

// selector keeps a source for each key computations read, and drops it when
// its last reader unlinks or is disposed.
type selector[K comparable] struct {
	rt      *runtime
	keys    map[K]*selectorKey
	current K
}

type selectorKey struct {
	subs    subscribers
	readers int
}

func newSelector[K comparable](cx *Scope, source func() K) *selector[K] {
	s := &selector[K]{rt: cx.rt, keys: map[K]*selectorKey{}}
	started := false
	cx.renderEffect(func() {
		k := source()
		rt := s.rt
		prevObs := rt.observer
		rt.observer = nil
		if started && k == s.current {
			rt.observer = prevObs
			return
		}
		prev := s.current
		s.current = k
		if !started {
			started = true
			rt.observer = prevObs
			return
		}
		if e := s.keys[prev]; e != nil {
			e.subs.notify(dirty)
		}
		if e := s.keys[k]; e != nil {
			e.subs.notify(dirty)
		}
		rt.observer = prevObs
	})
	return s
}

func (s *selector[K]) is(key K) bool {
	rt := s.rt
	reader := rt.observer
	if reader == nil || reader.dead {
		return key == s.current
	}
	e := s.keys[key]
	if e == nil {
		e = &selectorKey{}
		e.subs.onRemove = func(rem int) {
			e.readers = rem
			if rem == 0 && s.keys[key] == e {
				delete(s.keys, key)
			}
		}
		s.keys[key] = e
	}
	subs := &e.subs
	if subs.lastObs == reader && subs.lastRun == reader.runSeq {
		return key == s.current
	}
	pos := int(reader.sourcePos)
	if pos < len(reader.sources) && reader.sources[pos].subs == subs {
		subs.lastObs = reader
		subs.lastRun = reader.runSeq
		reader.sourcePos = uint32(pos + 1)
		return key == s.current
	}
	rt.trackSlow(subs, reader)
	e.readers = len(subs.list)
	return key == s.current
}
