// Package ratelimit ограничивает частоту запросов от одного клиента.
//
// Оценка адреса нагружает процессор ML-сервиса, поэтому публичный сервис
// защищается от перегрузки: каждому клиенту выдаётся «ведро» токенов
// (алгоритм token bucket) — короткий всплеск разрешён, постоянный поток нет.
package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// idleTTL — через сколько без запросов клиент забывается; так память не растёт.
const idleTTL = 10 * time.Minute

type client struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// Limiter хранит ведро токенов для каждого клиента. Безопасен для конкурентного вызова.
type Limiter struct {
	mu        sync.Mutex
	rps       rate.Limit
	burst     int
	clients   map[string]*client
	lastSweep time.Time
	now       func() time.Time
}

// New создаёт ограничитель: rps — устойчивая частота, burst — допустимый всплеск.
func New(rps float64, burst int) *Limiter {
	return &Limiter{
		rps:     rate.Limit(rps),
		burst:   burst,
		clients: make(map[string]*client),
		now:     time.Now,
	}
}

// Allow решает, обслужить ли запрос клиента key (обычно IP-адрес).
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	c, ok := l.clients[key]
	if !ok {
		c = &client{limiter: rate.NewLimiter(l.rps, l.burst)}
		l.clients[key] = c
	}
	c.lastSeen = now
	return c.limiter.AllowN(now, 1)
}

// sweep раз в idleTTL удаляет давно молчащих клиентов (без фоновой горутины).
func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < idleTTL {
		return
	}
	for key, c := range l.clients {
		if now.Sub(c.lastSeen) > idleTTL {
			delete(l.clients, key)
		}
	}
	l.lastSweep = now
}

// Len — число отслеживаемых клиентов (для тестов и диагностики).
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.clients)
}
