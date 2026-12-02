package readreceipt

import (
	"context"
	"time"

	"github.com/francesandprincesss/new-telegram/internal/apperror"
	"github.com/francesandprincesss/new-telegram/internal/event"
	"github.com/google/uuid"
)

type Service struct {
	repository Repository
	messages   MessageAccess
	dialogs    DialogAccess
	events     Publisher
}

const MaxMessagesPerReceipt = 100

func NewService(repository Repository, messages MessageAccess, dialogs DialogAccess, events Publisher) *Service {
	return &Service{repository: repository, messages: messages, dialogs: dialogs, events: events}
}

func (s *Service) MarkRead(ctx context.Context, actorID, dialogID, upToMessageID uuid.UUID) (MarkResult, error) {
	messageDialogID, senderID, participants, err := s.messages.EnsureMessageParticipant(ctx, upToMessageID, actorID)
	if err != nil {
		return MarkResult{}, err
	}
	if messageDialogID != dialogID {
		return MarkResult{}, apperror.New(apperror.CodeInvalidArgument, "message does not belong to the dialog")
	}
	if senderID == actorID {
		return MarkResult{}, apperror.New(apperror.CodeInvalidArgument, "cannot mark your own message as read")
	}
	result, err := s.repository.MarkThrough(ctx, dialogID, actorID, upToMessageID, time.Now().UTC())
	if err != nil {
		return MarkResult{}, err
	}
<<<<<<< HEAD
	if result.MarkedCount > 0 {
		s.events.PublishTo(participants[:], event.Event{
			ID: uuid.New(), OccurredAt: result.ReadAt,
			Payload: event.MessagesRead{
				DialogID: dialogID, ReaderID: actorID, UpToMessageID: upToMessageID, ReadAt: result.ReadAt,
			},
		})
	}
	return result, nil
}
=======
	s.publishRead(participants, result, event.MessagesRead{DialogID: dialogID, ReaderID: actorID, UpToMessageID: upToMessageID})
	return result, nil
}

func (s *Service) MarkMessagesRead(ctx context.Context, actorID, dialogID uuid.UUID, messageIDs []uuid.UUID) (MarkResult, error) {
	if len(messageIDs) == 0 || len(messageIDs) > MaxMessagesPerReceipt {
		return MarkResult{}, apperror.New(apperror.CodeInvalidArgument, "message_ids must contain between 1 and 100 IDs")
	}
	participants, err := s.dialogs.Participants(ctx, dialogID)
	if err != nil {
		return MarkResult{}, err
	}
	if actorID != participants[0] && actorID != participants[1] {
		return MarkResult{}, apperror.New(apperror.CodeForbidden, "dialog access denied")
	}
	seen := make(map[uuid.UUID]bool, len(messageIDs))
	ids := make([]uuid.UUID, 0, len(messageIDs))
	for _, id := range messageIDs {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	result, err := s.repository.MarkMessages(ctx, dialogID, actorID, ids, time.Now().UTC())
	if err != nil {
		return MarkResult{}, err
	}
	s.publishRead(participants, result, event.MessagesRead{DialogID: dialogID, ReaderID: actorID, MessageIDs: result.MarkedIDs})
	return result, nil
}

func (s *Service) publishRead(participants [2]uuid.UUID, result MarkResult, payload event.MessagesRead) {
	if result.MarkedCount > 0 {
		payload.ReadAt = result.ReadAt
		s.events.PublishTo(participants[:], event.Event{
			ID: uuid.New(), OccurredAt: result.ReadAt, Payload: payload,
		})
	}
}
>>>>>>> origin/feature/message-and-event
