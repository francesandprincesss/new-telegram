package message

import (
	"context"

	chatv1 "github.com/francesandprincesss/new-telegram/gen/chat/v1"
	"github.com/francesandprincesss/new-telegram/internal/grpcutil"
	"github.com/francesandprincesss/new-telegram/internal/reaction"
	"github.com/francesandprincesss/new-telegram/internal/session"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Handler struct {
	chatv1.UnimplementedMessageServiceServer
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{
		service: service,
	}
}

func (h *Handler) Register(server *grpc.Server) {
	chatv1.RegisterMessageServiceServer(server, h)
}

func (h *Handler) SendMessage(ctx context.Context, req *chatv1.SendMessageRequest) (*chatv1.Message, error) {
	userID, err := session.UserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "authentication is required")
	}

	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	dialogID, err := uuid.Parse(req.GetDialogId())
	if err != nil || dialogID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "invalid dialog_id")
	}

	message, err := h.service.SendMessage(ctx, userID, dialogID, req.GetBody())
	if err != nil {
		return nil, grpcutil.Error(err)
	}

	return ToProto(message), nil
}

func (h *Handler) ListMessages(ctx context.Context, req *chatv1.ListMessagesRequest) (*chatv1.ListMessagesResponse, error) {
	userID, err := session.UserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "authentication is required")
	}

	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	limit := int(req.GetPageSize())

	if limit == 0 {
		limit = 15
	}

	if limit < 0 || limit > 15 {
		return nil, status.Error(codes.InvalidArgument, "invalid page size")
	}

	dialogID, err := uuid.Parse(req.GetDialogId())
	if err != nil || dialogID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "invalid dialog_id")
	}

	messages, nextToken, err := h.service.ListMessages(ctx, userID, dialogID, limit, req.GetPageToken())
	if err != nil {
		return nil, grpcutil.Error(err)
	}

	pbMessages := make([]*chatv1.Message, 0, len(messages))

	for _, message := range messages {
		pbMessages = append(pbMessages, ToProto(message))
	}

	return &chatv1.ListMessagesResponse{
		Messages: pbMessages,
		PageInfo: &chatv1.PageInfo{NextPageToken: nextToken},
	}, nil
}

func ToProto(value Message) *chatv1.Message {
	result := &chatv1.Message{
		Id: value.ID.String(), DialogId: value.DialogID.String(), SenderId: value.SenderID.String(),
		Body: value.Body, CreatedAt: timestamppb.New(value.CreatedAt),
	}
	if value.ReadAt != nil {
		result.ReadAt = timestamppb.New(*value.ReadAt)
	}
	for _, entry := range value.Reactions {
		result.Reactions = append(result.Reactions, reaction.ToProto(entry))
	}
	return result
}
