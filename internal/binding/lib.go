package binding

import "github.com/oozl-ui/ccall"

// load opens the first of names that loads, or returns 0 if none does.
func load(names []string) ccall.Library {
	h, err := ccall.Open(names...)
	if err != nil {
		return 0
	}
	return h
}

// lookup returns name's address in h, or 0.
func lookup(h ccall.Library, name string) uintptr {
	if h == 0 {
		return 0
	}
	p, err := h.Lookup(name)
	if err != nil {
		return 0
	}
	return p
}
