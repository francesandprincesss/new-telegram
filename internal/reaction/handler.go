package reaction

import (
	"context"
	"strings"

	chatv1 "github.com/francesandprincesss/new-telegram/gen/chat/v1"
	"github.com/francesandprincesss/new-telegram/internal/grpcutil"
	"github.com/francesandprincesss/new-telegram/internal/session"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const enumPrefix = "REACTION_TYPE_"

type Handler struct {
	chatv1.UnimplementedReactionServiceServer
	service *Service
}

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) SetReaction(ctx context.Context, req *chatv1.SetReactionRequest) (*chatv1.ReactionState, error) {
	actorID, messageID, err := reactionTarget(ctx, req.GetMessageId())
	if err != nil {
		return nil, err
	}
	kind := Type(strings.TrimPrefix(req.GetReaction().String(), enumPrefix))
	result, err := h.service.SetReaction(ctx, actorID, messageID, kind)
	if err != nil {
		return nil, grpcutil.Error(err)
	}
	return ToProto(result), nil
}

func (h *Handler) RemoveReaction(ctx context.Context, req *chatv1.RemoveReactionRequest) (*chatv1.RemoveReactionResponse, error) {
	actorID, messageID, err := reactionTarget(ctx, req.GetMessageId())
	if err != nil {
		return nil, err
	}
	removed, err := h.service.RemoveReaction(ctx, actorID, messageID)
	if err != nil {
		return nil, grpcutil.Error(err)
	}
	return &chatv1.RemoveReactionResponse{Removed: removed}, nil
}

func reactionTarget(ctx context.Context, rawID string) (uuid.UUID, uuid.UUID, error) {
	actorID, err := session.UserID(ctx)
	if err != nil {
		return uuid.Nil, uuid.Nil, status.Error(codes.Unauthenticated, "authentication is required")
	}
	messageID, err := uuid.Parse(rawID)
	if err != nil || messageID == uuid.Nil {
		return uuid.Nil, uuid.Nil, status.Error(codes.InvalidArgument, "message_id must be a UUID")
	}
	return actorID, messageID, nil
}

func ToProto(value Reaction) *chatv1.ReactionState {
	return &chatv1.ReactionState{
		MessageId: value.MessageID.String(),
		UserId:    value.UserID.String(),
		Reaction:  chatv1.ReactionType(chatv1.ReactionType_value[enumPrefix+string(value.Type)]),
		CreatedAt: timestamppb.New(value.CreatedAt),
		UpdatedAt: timestamppb.New(value.UpdatedAt),
	}
}
