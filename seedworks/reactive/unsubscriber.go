// Package reactive содержит реактивные паттерны: управление подписками.
package reactive

import (
	"reflect"
	"sync"
)

// Unsubscriber отписывает наблюдателя. Close безопасен для конкурентных вызовов
// и гарантированно выполняет отписку не более одного раза.
// Unsubscriber нельзя копировать после первого использования.
type Unsubscriber[T any] struct {
	once   sync.Once
	remove func()
}

// Close отписывает наблюдателя. Повторные вызовы, вызовы нулевого значения и
// вызовы для nil-получателя ничего не делают. Close всегда возвращает nil.
func (u *Unsubscriber[T]) Close() error {
	if u == nil {
		return nil
	}
	u.once.Do(func() {
		if u.remove != nil {
			u.remove()
		}
	})
	return nil
}

// subscriptionGeneration идентифицирует конкретное поколение подписки.
// Ненулевой размер гарантирует различие адресов разных поколений.
type subscriptionGeneration struct {
	_ byte
}

// legacyObserversMu общий для NewUnsubscriber и всех созданных им дескрипторов.
var legacyObserversMu sync.Mutex

// NewUnsubscriber создаёт объект отписки и добавляет наблюдателя в список.
// Сигнатура сохранена для совместимости. Равные наблюдатели не дублируются и
// подписки не имеют подсчёта ссылок: Close дескриптора удаляет текущее равное
// значение. Поэтому старый дескриптор дубликата нельзя использовать после
// пересоздания равной подписки; SubscriptionSet защищает и от этого случая.
//
// Все дескрипторы используют общую синхронизацию. Прямой доступ к срезу не
// должен конкурировать с NewUnsubscriber или Close. Нулевой срез поддерживается;
// nil-указатель на срез возвращает неактивный дескриптор. Значения, которые не
// равны самим себе (NaN или несравнимые динамические значения interface-типа),
// также возвращают неактивный дескриптор; для них используйте SubscriptionSet.
func NewUnsubscriber[T comparable](observers *[]T, observer T) *Unsubscriber[T] {
	if observers == nil || !equalObservers(observer, observer) {
		return &Unsubscriber[T]{}
	}

	legacyObserversMu.Lock()
	defer legacyObserversMu.Unlock()

	for _, current := range *observers {
		if equalObservers(current, observer) {
			return newLegacyUnsubscriber(observers, observer)
		}
	}
	*observers = append(*observers, observer)
	return newLegacyUnsubscriber(observers, observer)
}

func newLegacyUnsubscriber[T comparable](observers *[]T, observer T) *Unsubscriber[T] {
	return &Unsubscriber[T]{
		remove: func() {
			legacyObserversMu.Lock()
			defer legacyObserversMu.Unlock()

			for i, current := range *observers {
				if equalObservers(current, observer) {
					*observers = removeAt(*observers, i)
					return
				}
			}
		},
	}
}

// equalObservers сравнивает значения без panic для interface-типов, чьи
// динамические значения не comparable. Такие значения считаются различными.
func equalObservers[T comparable](left, right T) bool {
	leftValue := reflect.ValueOf(left)
	rightValue := reflect.ValueOf(right)
	if !leftValue.IsValid() || !rightValue.IsValid() {
		return leftValue.IsValid() == rightValue.IsValid()
	}
	if leftValue.Type() != rightValue.Type() {
		return false
	}
	if !leftValue.Comparable() || !rightValue.Comparable() {
		return false
	}
	return left == right
}

// removeAt удаляет элемент, сохраняя порядок и очищая последнюю ячейку,
// чтобы удалённое значение не удерживалось в backing array.
func removeAt[T any](items []T, index int) []T {
	copy(items[index:], items[index+1:])
	last := len(items) - 1
	var zero T
	items[last] = zero
	return items[:last]
}
