package characteristics

import (
	"time"

	"github.com/google/uuid"
)

// HasVersion указывает, что объект имеет версионность.
// Тип T определяет тип данных для версионирования.
type HasVersion[T any] interface {
	// Version возвращает версию объекта.
	// Ожидаемое использование — дата создания версии в миллисекундах (Unix timestamp).
	Version() T
}

// HasInt64Version указывает, что объект имеет версионность с типом int64.
type HasInt64Version interface {
	HasVersion[int64]
}

// Versioning предоставляет частичную реализацию версии для передачи в другие параметры.
type Versioning struct {
	stamp            int64
	correlationToken uuid.UUID
}

// NewVersioning создаёт экземпляр Versioning из времени вызова команды.
// Маркер корреляции устанавливается в uuid.Nil для совместимости со старым API.
func NewVersioning(stamp time.Time) Versioning {
	return NewVersioningWithCorrelationToken(stamp, uuid.Nil)
}

// NewVersioningWithCorrelationToken создаёт экземпляр Versioning с маркером
// корреляции и версией в UTC Unix-миллисекундах.
func NewVersioningWithCorrelationToken(stamp time.Time, correlationToken uuid.UUID) Versioning {
	return Versioning{
		stamp:            stamp.UTC().UnixMilli(),
		correlationToken: correlationToken,
	}
}

// Version возвращает дату создания версии в формате Unix-миллисекунд.
func (v Versioning) Version() int64 {
	return v.stamp
}

// CorrelationToken возвращает маркер корреляции команды.
func (v Versioning) CorrelationToken() uuid.UUID {
	return v.correlationToken
}
