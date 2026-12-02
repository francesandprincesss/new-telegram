package readreceipt

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	chatv1 "github.com/francesandprincesss/new-telegram/gen/chat/v1"
	"github.com/francesandprincesss/new-telegram/internal/event"
	"github.com/francesandprincesss/new-telegram/internal/session"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type readAccessStub struct {
	reader, sender, dialog uuid.UUID
}

func (s readAccessStub) Participants(context.Context, uuid.UUID) ([2]uuid.UUID, error) {
	return [2]uuid.UUID{s.reader, s.sender}, nil
}

func (s readAccessStub) EnsureMessageParticipant(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, uuid.UUID, [2]uuid.UUID, error) {
	return s.dialog, s.sender, [2]uuid.UUID{s.reader, s.sender}, nil
}

type receiptRepositoryStub struct {
	ids    []uuid.UUID
	cutoff uuid.UUID
	result MarkResult
	err    error
}

func (r *receiptRepositoryStub) MarkThrough(_ context.Context, _, _, cutoff uuid.UUID, _ time.Time) (MarkResult, error) {
	r.cutoff = cutoff
	return r.result, r.err
}

func (r *receiptRepositoryStub) MarkMessages(_ context.Context, _, _ uuid.UUID, ids []uuid.UUID, _ time.Time) (MarkResult, error) {
	r.ids = ids
	return r.result, r.err
}

type readPublisherStub struct {
	recipients []uuid.UUID
	events     []event.Event
}

func (p *readPublisherStub) PublishTo(recipients []uuid.UUID, evt event.Event) {
	p.recipients = recipients
	p.events = append(p.events, evt)
}

func TestMarkReadRPC(t *testing.T) {
	access := readAccessStub{reader: uuid.New(), sender: uuid.New(), dialog: uuid.New()}
	messageID := uuid.New()
	alreadyRead := uuid.New()
	stamp := time.Unix(1_700_000_000, 0).UTC()
	repo := &receiptRepositoryStub{result: MarkResult{MarkedCount: 1, ReadAt: stamp, MarkedIDs: []uuid.UUID{messageID}}}
	publisher := &readPublisherStub{}
	handler := NewHandler(NewService(repo, access, access, publisher))
	ctx := session.WithUserID(context.Background(), access.reader)
	exact := &chatv1.MarkReadRequest{DialogId: access.dialog.String(), MessageIds: []string{alreadyRead.String(), messageID.String(), messageID.String()}}

	got, err := handler.MarkRead(ctx, exact)
	if err != nil || got.GetMarkedCount() != 1 || !got.GetReadAt().AsTime().Equal(stamp) {
		t.Fatalf("MarkRead() = %v, %v", got, err)
	}
	if !slices.Equal(repo.ids, []uuid.UUID{alreadyRead, messageID}) || !slices.Equal(publisher.recipients, []uuid.UUID{access.reader, access.sender}) {
		t.Fatalf("marked IDs = %v, recipients = %v", repo.ids, publisher.recipients)
	}
	read := publisher.events[0].Payload.(event.MessagesRead)
	if !slices.Equal(read.MessageIDs, []uuid.UUID{messageID}) || read.UpToMessageID != uuid.Nil {
		t.Fatalf("exact payload = %+v", read)
	}

	repo.result.MarkedCount = 0
	got, err = handler.MarkRead(ctx, exact)
	if err != nil || got.GetMarkedCount() != 0 || !got.GetReadAt().AsTime().Equal(stamp) || len(publisher.events) != 1 {
		t.Fatalf("duplicate MarkRead() = %v, %v, %d events", got, err, len(publisher.events))
	}

	repo.result.MarkedCount = 2
	cutoff := &chatv1.MarkReadRequest{DialogId: access.dialog.String(), UpToMessageId: messageID.String()}
	got, err = handler.MarkRead(ctx, cutoff)
	if err != nil || got.GetMarkedCount() != 2 || repo.cutoff != messageID {
		t.Fatalf("cutoff MarkRead() = %v, %v, cutoff %s", got, err, repo.cutoff)
	}
	read = publisher.events[1].Payload.(event.MessagesRead)
	if read.UpToMessageID != messageID || len(read.MessageIDs) != 0 {
		t.Fatalf("cutoff payload = %+v", read)
	}

	repo.err = errors.New("storage failed")
	_, err = handler.MarkRead(ctx, exact)
	if status.Code(err) != codes.Internal || len(publisher.events) != 2 {
		t.Fatalf("failed MarkRead() = %v, %d events", err, len(publisher.events))
	}
}

func TestMarkReadRPCRejectsInvalidRequests(t *testing.T) {
	access := readAccessStub{reader: uuid.New(), sender: uuid.New(), dialog: uuid.New()}
	id := uuid.NewString()
	handler := NewHandler(NewService(nil, access, access, nil))
	ctx := session.WithUserID(context.Background(), access.reader)
	tests := []struct {
		name string
		ctx  context.Context
		req  *chatv1.MarkReadRequest
		code codes.Code
	}{
		{"unauthenticated", context.Background(), nil, codes.Unauthenticated},
		{"missing IDs", ctx, &chatv1.MarkReadRequest{DialogId: access.dialog.String()}, codes.InvalidArgument},
		{"both modes", ctx, &chatv1.MarkReadRequest{DialogId: access.dialog.String(), UpToMessageId: id, MessageIds: []string{id}}, codes.InvalidArgument},
		{"invalid UUID", ctx, &chatv1.MarkReadRequest{DialogId: access.dialog.String(), MessageIds: []string{"bad"}}, codes.InvalidArgument},
		{"other dialog cutoff", ctx, &chatv1.MarkReadRequest{DialogId: uuid.NewString(), UpToMessageId: id}, codes.InvalidArgument},
		{"own cutoff", session.WithUserID(ctx, access.sender), &chatv1.MarkReadRequest{DialogId: access.dialog.String(), UpToMessageId: id}, codes.InvalidArgument},
		{"outsider", session.WithUserID(ctx, uuid.New()), &chatv1.MarkReadRequest{DialogId: access.dialog.String(), MessageIds: []string{id}}, codes.PermissionDenied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := handler.MarkRead(tt.ctx, tt.req)
			if status.Code(err) != tt.code {
				t.Fatalf("MarkRead() = %v, want %v", err, tt.code)
			}
		})
	}
}
