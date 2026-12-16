// Package redis предоставляет Redis реализацию Read Store.
package redis

import "time"

const defaultScanCount int64 = 100

// Options — настройки Redis Read Store.
type Options struct {
	// ConnectionString — строка подключения к Redis.
	ConnectionString string

	// KeyPrefix — префикс ключей в Redis. Versioned keys have the exact layout
	// {keyPrefix}{modelType}:{id}.
	KeyPrefix string

	// TTL is applied by VersionedReadModelStore on every strictly newer write.
	// Zero means no expiration and removes an existing TTL; negative is invalid.
	TTL time.Duration

	// ScanCount is the COUNT hint for each SCAN call. Zero uses the default of
	// 100. It is a hint, not a page-size guarantee; reads always exhaust cursors.
	ScanCount int64
}

// DefaultOptions возвращает настройки по умолчанию.
func DefaultOptions() Options {
	return Options{
		ConnectionString: "localhost:6379",
		KeyPrefix:        "readmodel:",
		TTL:              0,
		ScanCount:        defaultScanCount,
	}
}
