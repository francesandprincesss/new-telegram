package readreceipt

import (
	"context"

	chatv1 "github.com/francesandprincesss/new-telegram/gen/chat/v1"
	"github.com/francesandprincesss/new-telegram/internal/grpcutil"
	"github.com/francesandprincesss/new-telegram/internal/session"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Handler struct {
	chatv1.UnimplementedReadReceiptServiceServer
	service *Service
}

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) MarkRead(ctx context.Context, req *chatv1.MarkReadRequest) (*chatv1.MarkReadResponse, error) {
	actorID, err := session.UserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "authentication is required")
	}
	dialogID, err := uuid.Parse(req.GetDialogId())
	if err != nil || dialogID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "dialog_id must be a UUID")
	}
	cutoff, exact := req.GetUpToMessageId(), req.GetMessageIds()
	if (cutoff == "") == (len(exact) == 0) {
		return nil, status.Error(codes.InvalidArgument, "provide either up_to_message_id or message_ids")
	}

	var result MarkResult
	if cutoff != "" {
		messageID, parseErr := uuid.Parse(cutoff)
		if parseErr != nil || messageID == uuid.Nil {
			return nil, status.Error(codes.InvalidArgument, "up_to_message_id must be a UUID")
		}
		result, err = h.service.MarkRead(ctx, actorID, dialogID, messageID)
	} else {
		if len(exact) > MaxMessagesPerReceipt {
			return nil, status.Error(codes.InvalidArgument, "message_ids must contain between 1 and 100 IDs")
		}
		ids := make([]uuid.UUID, 0, len(exact))
		for _, rawID := range exact {
			messageID, parseErr := uuid.Parse(rawID)
			if parseErr != nil || messageID == uuid.Nil {
				return nil, status.Error(codes.InvalidArgument, "message_ids must contain UUIDs")
			}
			ids = append(ids, messageID)
		}
		result, err = h.service.MarkMessagesRead(ctx, actorID, dialogID, ids)
	}
	if err != nil {
		return nil, grpcutil.Error(err)
	}
	return &chatv1.MarkReadResponse{MarkedCount: result.MarkedCount, ReadAt: timestamppb.New(result.ReadAt)}, nil
}
