package message

import (
	"time"

	"github.com/francesandprincesss/new-telegram/internal/reaction"
	"github.com/google/uuid"
)

type Message struct {
	ID        uuid.UUID
	DialogID  uuid.UUID
	SenderID  uuid.UUID
	Body      string
	CreatedAt time.Time
<<<<<<< HEAD
	ReadAt    *time.Time          `gorm:"->"`
=======
	ReadAt    *time.Time
>>>>>>> origin/feature/message-and-event
	Reactions []reaction.Reaction `gorm:"-"`
}

type NewMessage struct {
	ID        uuid.UUID
	DialogID  uuid.UUID
	SenderID  uuid.UUID
	Body      string
	CreatedAt time.Time
}

type Cursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}
