package reaction

import (
	"context"
	"slices"
	"testing"

	chatv1 "github.com/francesandprincesss/new-telegram/gen/chat/v1"
	"github.com/francesandprincesss/new-telegram/internal/apperror"
	"github.com/francesandprincesss/new-telegram/internal/event"
	"github.com/francesandprincesss/new-telegram/internal/session"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type reactionAccessStub struct {
	users [2]uuid.UUID
}

func (s reactionAccessStub) EnsureMessageParticipant(_ context.Context, _, userID uuid.UUID) (uuid.UUID, uuid.UUID, [2]uuid.UUID, error) {
	if !slices.Contains(s.users[:], userID) {
		return uuid.Nil, uuid.Nil, s.users, apperror.New(apperror.CodeForbidden, "dialog access denied")
	}
	return uuid.New(), s.users[1], s.users, nil
}

type reactionRepositoryStub struct {
	reaction Reaction
}

func (r *reactionRepositoryStub) Upsert(_ context.Context, value Reaction) (Reaction, error) {
	r.reaction = value
	return value, nil
}

func (r *reactionRepositoryStub) Delete(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	removed := r.reaction.Type != ""
	r.reaction = Reaction{}
	return removed, nil
}

type reactionPublisherStub struct {
	recipients []uuid.UUID
	values     []event.ReactionChanged
}

func (p *reactionPublisherStub) PublishTo(recipients []uuid.UUID, evt event.Event) {
	p.recipients = recipients
	p.values = append(p.values, evt.Payload.(event.ReactionChanged))
}

func TestReactionRPCsPersistAndPublish(t *testing.T) {
	users := [2]uuid.UUID{uuid.New(), uuid.New()}
	ctx := session.WithUserID(context.Background(), users[0])
	repo := &reactionRepositoryStub{}
	publisher := &reactionPublisherStub{}
	handler := NewHandler(NewService(repo, reactionAccessStub{users: users}, publisher))
	id := uuid.NewString()
	set := &chatv1.SetReactionRequest{MessageId: id, Reaction: chatv1.ReactionType_REACTION_TYPE_LOVE}
	got, err := handler.SetReaction(ctx, set)
	if err != nil || got.GetMessageId() != id || got.GetReaction() != set.GetReaction() || repo.reaction.Type != Love {
		t.Fatalf("SetReaction() = %v, %v, persisted %+v", got, err, repo.reaction)
	}
	if !slices.Equal(publisher.recipients, users[:]) || publisher.values[0].Reaction != "LOVE" {
		t.Fatalf("published = %v %v", publisher.recipients, publisher.values)
	}

	remove := &chatv1.RemoveReactionRequest{MessageId: id}
	for i := 0; i < 2; i++ {
		result, err := handler.RemoveReaction(ctx, remove)
		if err != nil || result.GetRemoved() != (i == 0) {
			t.Fatalf("RemoveReaction() = %v, %v", result, err)
		}
	}
	if len(publisher.values) != 2 || !publisher.values[1].Removed {
		t.Fatalf("published = %v", publisher.values)
	}

	_, err = handler.SetReaction(session.WithUserID(ctx, uuid.New()), set)
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("outsider SetReaction() = %v", err)
	}
	set.Reaction = 99
	_, err = handler.SetReaction(ctx, set)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid SetReaction() = %v", err)
	}
}
