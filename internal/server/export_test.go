package server

// Routes is the list New registers.
func Routes() []string {
	var all []string
	for _, rt := range (&Server{}).routes(nil) {
		all = append(all, rt.pattern)
	}
	return all
}

// Watched is what a page may follow.
func Watched() []string { return watched }

var Slot = slot
