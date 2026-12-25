package lbexport

import "io"

// ListenEntries names the entries Walk reads, in order.
func (a *Archive) ListenEntries() []string {
	names := make([]string, len(a.listens))
	for i, f := range a.listens {
		names[i] = f.Name
	}
	return names
}

// ReadListenEntries reads every listen entry whole in one pass, through the bounded reader.
func (a *Archive) ReadListenEntries() ([][]byte, error) {
	p := a.zip.NewPass()
	var out [][]byte
	for _, f := range a.listens {
		rc, err := p.Open(f)
		if err != nil {
			return out, err
		}
		var data []byte
		buf := make([]byte, 7) // small reads: the count must hold across many of them
		for {
			n, err := rc.Read(buf)
			data = append(data, buf[:n]...)
			if err == io.EOF {
				break
			}
			if err != nil {
				_ = rc.Close()
				return out, err
			}
		}
		_ = rc.Close()
		out = append(out, data)
	}
	return out, nil
}
