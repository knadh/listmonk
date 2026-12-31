package fifo

import (
	"sync"
	"testing"
)

func TestEviction(t *testing.T) {
	c := New[int, string](2)
	c.Set(0, "first")
	c.Set(1, "second")
	c.Set(0, "updated")

	if v, ok := c.Get(0); !ok || v != "updated" {
		t.Fatal("missing updated value")
	}

	for i := 2; i < 6; i++ {
		c.Set(i, "new")
		if _, ok := c.Get(i - 2); ok {
			t.Fatalf("key %d was not evicted", i-2)
		}

		if _, ok := c.Get(i - 1); !ok {
			t.Fatalf("key %d was evicted early", i-1)
		}
	}
}

func TestConcurrentAccess(t *testing.T) {
	c := New[int, int](8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for i := range 100 {
				c.Set(i, i)
				if v, ok := c.Get(i); ok && v != i {
					t.Errorf("key %d returned %d", i, v)
				}
			}
		})
	}
	wg.Wait()
}
