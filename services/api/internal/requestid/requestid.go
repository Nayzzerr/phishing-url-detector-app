// Package requestid передаёт идентификатор запроса через context.
//
// Идентификатор приходит в заголовке X-Request-ID (или создаётся API), пишется в
// журнал каждого сервиса и пересылается ML-сервису: по нему связываются записи
// одного запроса в журналах разных контейнеров.
package requestid

import (
	"context"
	"crypto/rand"
	"encoding/hex"
)

// Header — имя HTTP-заголовка с идентификатором.
const Header = "X-Request-ID"

type ctxKey struct{}

// With возвращает контекст с идентификатором запроса.
func With(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// From возвращает идентификатор из контекста или пустую строку.
func From(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// New создаёт случайный идентификатор из 16 байт в шестнадцатеричной записи.
func New() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read не возвращает ошибок с Go 1.24
	return hex.EncodeToString(b[:])
}
