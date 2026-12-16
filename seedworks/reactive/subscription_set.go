package reactive

import "sync"

// SubscriptionSet владеет синхронизированным набором наблюдателей.
// Нулевое значение готово к использованию, а все методы безопасны для
// конкурентных вызовов. SubscriptionSet нельзя копировать после использования.
type SubscriptionSet[T comparable] struct {
	mu          sync.Mutex
	observers   []T
	generations []*subscriptionGeneration
}

// NewSubscriptionSet создаёт пустой потокобезопасный набор подписок.
func NewSubscriptionSet[T comparable]() *SubscriptionSet[T] {
	return &SubscriptionSet[T]{}
}

// Subscribe добавляет наблюдателя и возвращает дескриптор отписки.
// Равные наблюдатели не дублируются; несравнимые динамические значения
// interface-типа считаются различными. Подписки не имеют подсчёта ссылок:
// Close любого дескриптора текущего поколения удаляет наблюдателя и делает
// остальные дескрипторы этого поколения неактивными. Следующая Subscribe создаёт
// новое поколение, которое старые дескрипторы не могут удалить.
func (s *SubscriptionSet[T]) Subscribe(observer T) *Unsubscriber[T] {
	s.mu.Lock()
	defer s.mu.Unlock()

	var generation *subscriptionGeneration
	for i, current := range s.observers {
		if equalObservers(current, observer) {
			generation = s.generations[i]
			break
		}
	}
	if generation == nil {
		generation = &subscriptionGeneration{}
		s.observers = append(s.observers, observer)
		s.generations = append(s.generations, generation)
	}

	return &Unsubscriber[T]{
		remove: func() {
			s.closeGeneration(generation)
		},
	}
}

func (s *SubscriptionSet[T]) closeGeneration(generation *subscriptionGeneration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, current := range s.generations {
		if current == generation {
			s.observers = removeAt(s.observers, i)
			s.generations = removeAt(s.generations, i)
			return
		}
	}
}

// Observers возвращает независимый снимок наблюдателей в порядке подписки.
// Изменение снимка не изменяет набор.
func (s *SubscriptionSet[T]) Observers() []T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]T(nil), s.observers...)
}

// Len возвращает текущее число наблюдателей.
func (s *SubscriptionSet[T]) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.observers)
}
