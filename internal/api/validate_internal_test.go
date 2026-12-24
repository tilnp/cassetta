package api

import (
	"strconv"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// The collector stops at errs.MaxFields failures. It looks each new one up in its list, so without the limit a body with
// hundreds of thousands of invalid items takes minutes (TestAHugeInvalidListGetsASmall400). Counted, not timed: a busy
// machine changes nothing.
func TestCollectorStopsAtTheMost(t *testing.T) {
	c := &collector{}
	for i := range 3 * errs.MaxFields {
		c.add("/items/"+strconv.Itoa(i), "enum")
		c.add("/items/"+strconv.Itoa(i), "enum") // noted once
	}
	if len(c.fields) != errs.MaxFields {
		t.Fatalf("%d failures kept, want %d", len(c.fields), errs.MaxFields)
	}
	for i, f := range c.fields {
		if want := "/items/" + strconv.Itoa(i); f.Path != want {
			t.Fatalf("failure %d is %s, want %s: the first ones, each once", i, f.Path, want)
		}
	}
}
