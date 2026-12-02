package chat

<<<<<<< HEAD
// TODO: Implement chat.v1.ChatServiceServer and validate UUID/page-token inputs.
=======
import (
	"context"

	chatv1 "github.com/francesandprincesss/new-telegram/gen/chat/v1"
	"github.com/francesandprincesss/new-telegram/internal/grpcutil"
	"github.com/francesandprincesss/new-telegram/internal/message"
	"github.com/francesandprincesss/new-telegram/internal/session"
	"github.com/francesandprincesss/new-telegram/internal/user"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Handler struct {
	chatv1.UnimplementedChatServiceServer
	service  *Service
	users    *user.Service
	messages *message.Service
}

func NewHandler(service *Service, users *user.Service, messages *message.Service) *Handler {
	return &Handler{
		service: service, users: users, messages: messages,
	}
}

func (h *Handler) Register(server *grpc.Server) {
	chatv1.RegisterChatServiceServer(server, h)
}

func (h *Handler) CreateDirectDialog(ctx context.Context, req *chatv1.CreateDirectDialogRequest) (*chatv1.Dialog, error) {
	userID, err := session.UserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "authentication requaired")
	}

	otherUserID, err := uuid.Parse(req.GetOtherUserId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid other_user_id")
	}

	dialog, err := h.service.CreateDirectDialog(ctx, userID, otherUserID)
	if err != nil {
		return nil, grpcutil.Error(err)
	}

	return h.dialogResult(ctx, userID, dialog)
}

func (h *Handler) ListDialogs(
	ctx context.Context, req *chatv1.ListDialogsRequest,
) (*chatv1.ListDialogsResponse, error) {

	userID, err := session.UserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "authentification requaired")
	}

	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is requaired")
	}

	limit := int(req.GetPageSize())

	if limit == 0 {
		limit = 15
	}

	if limit < 0 || limit > 15 {
		return nil, status.Error(codes.InvalidArgument, "invalid page size")
	}

	token := req.GetPageToken()

	cursor, err := decodePageToken(token)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid page token")
	}

	dialogs, err := h.service.ListDialogs(ctx, userID, cursor, limit)
	if err != nil {
		return nil, grpcutil.Error(err)
	}

	hasNext := len(dialogs) > limit

	if hasNext {
		dialogs = dialogs[:limit]
	}

	pbDialogs := make([]*chatv1.Dialog, 0, len(dialogs))

	for _, dialog := range dialogs {
		result, err := h.dialogResult(ctx, userID, dialog)
		if err != nil {
			return nil, err
		}
		pbDialogs = append(pbDialogs, result)
	}

	if hasNext {
		lastDialog := dialogs[len(dialogs)-1]

		nextToken, err := encodePageToken(&Cursor{
			UpdatedAt: lastDialog.UpdatedAt,
			ID:        lastDialog.ID,
		})
		if err != nil {
			return nil, status.Error(codes.Internal, "failed to encode page token")
		}

		response := &chatv1.ListDialogsResponse{
			Dialogs: pbDialogs,
			PageInfo: &chatv1.PageInfo{
				NextPageToken: nextToken,
			},
		}

		return response, nil

	}

	response := &chatv1.ListDialogsResponse{
		Dialogs: pbDialogs,
		PageInfo: &chatv1.PageInfo{
			NextPageToken: "",
		},
	}

	return response, nil
}

func (h *Handler) dialogResult(ctx context.Context, userID uuid.UUID, dialog Dialog) (*chatv1.Dialog, error) {
	peerID := dialog.UserHighID
	if peerID == userID {
		peerID = dialog.UserLowID
	}
	peer, err := h.users.Get(ctx, peerID)
	if err != nil {
		return nil, grpcutil.Error(err)
	}
	last, unread, err := h.messages.DialogSummary(ctx, userID, dialog.ID)
	if err != nil {
		return nil, grpcutil.Error(err)
	}
	result := &chatv1.Dialog{
		Id: dialog.ID.String(), Peer: user.SummaryToProto(peer), UnreadCount: unread,
		CreatedAt: timestamppb.New(dialog.CreatedAt), UpdatedAt: timestamppb.New(dialog.UpdatedAt),
	}
	if last != nil {
		result.LastMessage = message.ToProto(*last)
	}
	return result, nil
}
>>>>>>> origin/feature/message-and-event
