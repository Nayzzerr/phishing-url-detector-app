package ratelimit

import (
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }
func newTestLimiter(c *clock) *Limiter   { l := New(1, 3); l.now = c.now; return l }
func allowN(l *Limiter, key string, n int) (allowed int) {
	for range n {
		if l.Allow(key) {
			allowed++
		}
	}
	return allowed
}

func TestBurstThenRefill(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := newTestLimiter(c)
	if got := allowN(l, "1.2.3.4", 5); got != 3 {
		t.Fatalf("во всплеске должно пройти 3 запроса, прошло %d", got)
	}
	c.advance(2 * time.Second)
	if got := allowN(l, "1.2.3.4", 5); got != 2 {
		t.Fatalf("за 2 секунды при 1 запросе/с должно накопиться 2 токена, прошло %d", got)
	}
}

func TestClientsAreIndependent(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := newTestLimiter(c)
	allowN(l, "a", 10)
	if !l.Allow("b") {
		t.Fatal("исчерпанный лимит одного клиента не должен влиять на другого")
	}
}

func TestIdleClientsAreForgotten(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := newTestLimiter(c)
	l.Allow("a")
	l.Allow("b")
	c.advance(idleTTL + time.Second)
	l.Allow("c")
	if l.Len() != 1 {
		t.Fatalf("молчащие клиенты должны удаляться, осталось %d", l.Len())
	}
}
