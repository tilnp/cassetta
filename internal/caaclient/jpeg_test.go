package caaclient_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"runtime"
	"testing"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/caafake"
)

// encoded is a w × h JPEG.
func encoded(t testing.TB, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// claiming is a JPEG whose header names another size than its picture's.
func claiming(t testing.TB, w, h uint16) []byte {
	t.Helper()
	b := encoded(t, 16, 16)
	i := bytes.Index(b, []byte{0xff, 0xc0}) // SOF0: marker, length (2), precision (1), height (2), width (2)
	if i < 0 {
		t.Fatal("no SOF0 marker")
	}
	binary.BigEndian.PutUint16(b[i+5:], h)
	binary.BigEndian.PutUint16(b[i+7:], w)
	return b
}

func TestCheckJPEG(t *testing.T) {
	var asPNG, asGIF bytes.Buffer
	if err := errors.Join(png.Encode(&asPNG, image.NewGray(image.Rect(0, 0, 16, 16))),
		gif.Encode(&asGIF, image.NewGray(image.Rect(0, 0, 16, 16)), nil)); err != nil {
		t.Fatal(err)
	}
	good := caafake.Picture(release, 250)
	html := []byte("<!doctype html><script>alert(1)</script>")
	for name, tc := range map[string]struct {
		body []byte
		ok   bool
	}{
		"a cover":              {good, true},
		"not square":           {encoded(t, 500, 333), true},
		"the largest":          {encoded(t, caaclient.MaxSide, caaclient.MaxSide), true},
		"bytes after the end":  {append(bytes.Clone(good), "\n\n"...), true}, // some encoders pad
		"too wide":             {encoded(t, caaclient.MaxSide+1, 10), false},
		"too high":             {encoded(t, 10, caaclient.MaxSide+1), false},
		"empty":                {nil, false},
		"PNG":                  {asPNG.Bytes(), false},
		"GIF":                  {asGIF.Bytes(), false},
		"HTML":                 {html, false},
		"HTML before a cover":  {append(bytes.Clone(html), good...), false},
		"only a header":        {good[:200], false},
		"cut in the middle":    {good[:len(good)/2], false},
		"without its last end": {good[:len(good)-2], false},
		"claims more":          {claiming(t, 32, 32), false},
		"claims nothing":       {claiming(t, 0, 0), false},
		"claims 65,000 px":     {claiming(t, 65000, 65000), false},
	} {
		if err := caaclient.CheckJPEG(tc.body); (err == nil) != tc.ok || err != nil && !errors.Is(err, caaclient.ErrNotJPEG) {
			t.Errorf("%s: %v, want ok = %v", name, err, tc.ok)
		}
	}
}

// ADR-0020: the size is checked before anything is decoded, so a header can't make Cassetta allocate a huge picture.
func TestCheckJPEGAllocatesNothingForAHugeClaim(t *testing.T) {
	b := claiming(t, 65000, 65000)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := caaclient.CheckJPEG(b); err == nil {
		t.Fatal("accepted")
	}
	runtime.ReadMemStats(&after)
	if n := after.TotalAlloc - before.TotalAlloc; n > 1<<20 {
		t.Fatalf("%d bytes allocated", n)
	}
}

// scans is a valid progressive JPEG of side × side gray pixels with n scans of 12 bytes. Each says "nothing here" for every
// block of the picture, which the decoder walks through.
func scans(side uint16, n int) []byte {
	b := []byte{0xff, 0xd8, 0xff, 0xdb, 0, 67, 0} // the start, and a quantization table of ones
	b = append(b, bytes.Repeat([]byte{1}, 64)...)
	b = append(b, 0xff, 0xc2, 0, 11, 8) // progressive, 8 bits
	b = binary.BigEndian.AppendUint16(b, side)
	b = binary.BigEndian.AppendUint16(b, side)
	b = append(b, 1, 1, 0x11, 0) // one component
	// The Huffman table of the AC coefficients: one code, a single 0 bit, for "the next 2^14 blocks or more are empty".
	b = append(b, 0xff, 0xc4, 0, 20, 0x10, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xe0)
	for range n {
		b = append(b, 0xff, 0xda, 0, 8, 1, 1, 0, 1, 63, 0, 0, 1)
	}
	return append(b, 0xff, 0xd9)
}

// A progressive JPEG can hold thousands of scans of a few bytes, and each one walks the whole picture: a file within the
// size limits would keep a processor busy for long. So the scans are counted first.
func TestCheckJPEGRefusesTooManyScans(t *testing.T) {
	if err := caaclient.CheckJPEG(scans(caaclient.MaxSide, 100)); err != nil {
		t.Fatalf("100 scans: %v", err)
	}
	if err := caaclient.CheckJPEG(scans(16, 101)); !errors.Is(err, caaclient.ErrNotJPEG) {
		t.Fatalf("101 scans: %v, want ErrNotJPEG", err)
	}
}

func TestFrontAcceptsOnlyAJPEG(t *testing.T) {
	fake := caafake.New()
	fake.Enqueue(
		caafake.Response{Status: 200, Header: map[string][]string{"Content-Type": {"image/jpeg"}}, Body: []byte("<html>")},
		caafake.Response{Status: 200, Header: map[string][]string{"Content-Type": {"text/html"}}, Body: caafake.Picture(release, 250)},
	)
	c := client(t, fake)
	_, err := c.Front(t.Context(), release, caaclient.Small)
	if !errors.Is(err, caaclient.ErrUpstream) || !errors.Is(err, caaclient.ErrNotJPEG) {
		t.Fatalf("HTML called a JPEG: %v", err)
	}
	quotesNothing(t, err)
	if _, err := c.Front(t.Context(), release, caaclient.Small); err != nil { // what the archive calls it doesn't matter
		t.Fatalf("a JPEG called HTML: %v", err)
	}
}

// Whatever the bytes are, CheckJPEG neither panics nor accepts a picture over the limits.
func FuzzCheckJPEG(f *testing.F) {
	f.Add(encoded(f, 16, 16))
	f.Add(claiming(f, 65000, 65000))
	f.Add(caafake.Picture(release, 32))
	f.Add([]byte("\xff\xd8\xff\xd9"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if caaclient.CheckJPEG(b) != nil {
			return
		}
		img, err := jpeg.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("accepted, but it doesn't decode: %v", err)
		}
		if s := img.Bounds().Size(); s.X < 1 || s.Y < 1 || s.X > caaclient.MaxSide || s.Y > caaclient.MaxSide {
			t.Fatalf("accepted at %v", s)
		}
	})
}
