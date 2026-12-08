package lbexport

// ListenEntries names the entries Walk reads, in order.
func (a *Archive) ListenEntries() []string {
	names := make([]string, len(a.listens))
	for i, f := range a.listens {
		names[i] = f.Name
	}
	return names
}
