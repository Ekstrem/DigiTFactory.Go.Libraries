package accepted

import (
	"time"

	"example.com/requestdto/domain"
	"example.com/requestdto/domainish"
	"example.com/requestdto/entitieslookalike"
	"github.com/google/uuid"
)

type ChatTitle string

type CreateChatCommand struct {
	ID          uuid.UUID
	ChatID      uuid.UUID
	Title       ChatTitle
	Count       int
	Tags        []string
	Labels      map[string]string
	CreatedAt   time.Time
	Parent      *uuid.UUID
	Attachments [4]string
	Flag        *bool
	Nested      []map[string][]int
}

func (CreateChatCommand) Validate() error { return nil }

type GetChatQuery struct {
	ChatID          uuid.UUID
	IncludeArchived bool
	Limit           *int
	IDs             []uuid.UUID
	Meta            map[string][]string
}

type CreateChatAlias = CreateChatCommand

type OrderRequest struct {
	Order domain.Order
}

type LookalikeCommand struct {
	Customer entitieslookalike.Customer
	Value    domainish.Value
	Name     string
	ID       uuid.UUID
	When     time.Time
}
