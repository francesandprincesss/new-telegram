package e2e

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	chatv1 "github.com/francesandprincesss/new-telegram/gen/chat/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestGRPCAuthentication(t *testing.T) {
	conn, ctx := connect(t)
	auth := chatv1.NewAuthServiceClient(conn)
	users := chatv1.NewUserServiceClient(conn)
	events := chatv1.NewEventServiceClient(conn)

	_, err := users.GetMe(ctx, &chatv1.GetMeRequest{})
	requireCode(t, "GetMe without credentials", err, codes.Unauthenticated)
	stream, err := events.SubscribeEvents(ctx, &chatv1.SubscribeEventsRequest{})
	if err == nil {
		_, err = stream.Recv()
	}
	requireCode(t, "SubscribeEvents without credentials", err, codes.Unauthenticated)

	for _, invalidLength := range []int{7, 73} {
		_, err := auth.Register(ctx, &chatv1.RegisterRequest{
			Username: "e2e_" + accountSuffix(),
			Password: strings.Repeat("я", invalidLength),
		})
		requireCode(t, "Register with invalid Unicode password length", err, codes.InvalidArgument)
	}

	account := register(t, ctx, auth)
	_, err = auth.Register(ctx, &chatv1.RegisterRequest{
		Username: strings.ToUpper(account.username),
		Password: account.password,
	})
	requireCode(t, "Register with duplicate username", err, codes.AlreadyExists)

	login, err := auth.Login(ctx, &chatv1.LoginRequest{
		Username: strings.ToUpper(account.username),
		Password: account.password,
	})
	requireCode(t, "Login", err, codes.OK)
	if login.GetUser().GetId() != account.id || login.GetAccessToken() == "" {
		t.Fatal("Login did not return credentials for the registered account")
	}

	me, err := users.GetMe(withToken(ctx, login.GetAccessToken()), &chatv1.GetMeRequest{})
	requireCode(t, "GetMe with login credentials", err, codes.OK)
	if me.GetId() != account.id || me.GetUsername() != account.username {
		t.Fatalf("GetMe returned unexpected identity %q (%q)", me.GetUsername(), me.GetId())
	}

	_, err = auth.Login(ctx, &chatv1.LoginRequest{
		Username: account.username,
		Password: strings.Repeat("x", 72),
	})
	requireCode(t, "Login with wrong password", err, codes.Unauthenticated)
}

func TestGRPCConversation(t *testing.T) {
	conn, ctx := connect(t)
	auth := chatv1.NewAuthServiceClient(conn)
	chats := chatv1.NewChatServiceClient(conn)
	messages := chatv1.NewMessageServiceClient(conn)
	receipts := chatv1.NewReadReceiptServiceClient(conn)
	reactions := chatv1.NewReactionServiceClient(conn)
	presence := chatv1.NewPresenceServiceClient(conn)
	events := chatv1.NewEventServiceClient(conn)

	sender := register(t, ctx, auth)
	reader := register(t, ctx, auth)
	outsider := register(t, ctx, auth)
	senderCtx := withToken(ctx, sender.token)
	readerCtx := withToken(ctx, reader.token)
	outsiderCtx := withToken(ctx, outsider.token)

	dialog, err := chats.CreateDirectDialog(senderCtx, &chatv1.CreateDirectDialogRequest{OtherUserId: reader.id})
	requireCode(t, "CreateDirectDialog", err, codes.OK)
	dialogID := dialog.GetId()
	if dialogID == "" || dialog.GetPeer().GetId() != reader.id {
		t.Fatal("CreateDirectDialog did not return the dialog with the requested peer")
	}

	sameDialog, err := chats.CreateDirectDialog(readerCtx, &chatv1.CreateDirectDialogRequest{OtherUserId: sender.id})
	requireCode(t, "CreateDirectDialog as the other member", err, codes.OK)
	if sameDialog.GetId() != dialogID || sameDialog.GetPeer().GetId() != sender.id {
		t.Fatal("CreateDirectDialog did not return the same dialog to the other member")
	}

	senderStream, _ := subscribe(t, senderCtx, events)
	readerStream, cancelReader := subscribe(t, readerCtx, events)

	unseen, err := messages.SendMessage(senderCtx, &chatv1.SendMessageRequest{
		DialogId: dialogID, Body: "Первое сообщение",
	})
	requireCode(t, "SendMessage for the first message", err, codes.OK)
	seen, err := messages.SendMessage(senderCtx, &chatv1.SendMessageRequest{
		DialogId: dialogID, Body: "Сообщение с реакцией 👋",
	})
	requireCode(t, "SendMessage for the second message", err, codes.OK)
	if unseen.GetId() == "" || seen.GetId() == "" || unseen.GetId() == seen.GetId() {
		t.Fatal("SendMessage did not return distinct message IDs")
	}

	created := receive(t, readerStream, "the second message", func(event *chatv1.EventEnvelope) bool {
		return event.GetMessageCreated().GetMessage().GetId() == seen.GetId()
	}).GetMessageCreated().GetMessage()
	if created.GetDialogId() != dialogID || created.GetSenderId() != sender.id || created.GetBody() != "Сообщение с реакцией 👋" {
		t.Fatal("MessageCreated did not contain the sent message")
	}

	historyRequest := &chatv1.ListMessagesRequest{DialogId: dialogID, PageSize: 1}
	_, err = messages.ListMessages(outsiderCtx, historyRequest)
	requireCode(t, "ListMessages as an outsider", err, codes.PermissionDenied)

	readRequest := &chatv1.MarkReadRequest{DialogId: dialogID, MessageIds: []string{seen.GetId()}}
	_, err = receipts.MarkRead(outsiderCtx, readRequest)
	requireCode(t, "MarkRead as an outsider", err, codes.PermissionDenied)
	_, err = receipts.MarkRead(senderCtx, readRequest)
	requireCode(t, "MarkRead on one's own message", err, codes.InvalidArgument)
	_, err = receipts.MarkRead(readerCtx, &chatv1.MarkReadRequest{
		DialogId: dialogID, MessageIds: []string{seen.GetId(), uuid.NewString()},
	})
	requireCode(t, "MarkRead with a nonexistent message in the batch", err, codes.InvalidArgument)

	read, err := receipts.MarkRead(readerCtx, readRequest)
	requireCode(t, "MarkRead for the second message", err, codes.OK)
	if read.GetMarkedCount() != 1 || read.GetReadAt() == nil {
		t.Fatalf("MarkRead returned count %d and timestamp %v", read.GetMarkedCount(), read.GetReadAt())
	}

	receipt := receive(t, senderStream, "the read receipt", func(event *chatv1.EventEnvelope) bool {
		return event.GetMessagesRead().GetDialogId() == dialogID
	}).GetMessagesRead()
	if receipt.GetReaderId() != reader.id || len(receipt.GetMessageIds()) != 1 || receipt.GetMessageIds()[0] != seen.GetId() ||
		receipt.GetReadAt() == nil || !receipt.GetReadAt().AsTime().Equal(read.GetReadAt().AsTime()) {
		t.Fatalf("MessagesRead did not match the RPC acknowledgment: %v", receipt)
	}

	repeated, err := receipts.MarkRead(readerCtx, readRequest)
	requireCode(t, "MarkRead again for the same message", err, codes.OK)
	if repeated.GetMarkedCount() != 0 || !repeated.GetReadAt().AsTime().Equal(read.GetReadAt().AsTime()) {
		t.Fatal("repeated MarkRead should keep the original timestamp and mark zero messages")
	}

	dialogs, err := chats.ListDialogs(readerCtx, &chatv1.ListDialogsRequest{})
	requireCode(t, "ListDialogs after reading the second message", err, codes.OK)
	if items := dialogs.GetDialogs(); len(items) != 1 || items[0].GetId() != dialogID ||
		items[0].GetUnreadCount() != 1 || items[0].GetLastMessage().GetId() != seen.GetId() {
		t.Fatalf("ListDialogs did not preserve the unread count and last message: %v", items)
	}

	const like = chatv1.ReactionType_REACTION_TYPE_LIKE
	reaction, err := reactions.SetReaction(readerCtx, &chatv1.SetReactionRequest{
		MessageId: seen.GetId(), Reaction: like,
	})
	requireCode(t, "SetReaction", err, codes.OK)
	if reaction.GetReaction() != like || reaction.GetUserId() != reader.id {
		t.Fatal("SetReaction did not return the requested reaction")
	}
	changed := receive(t, senderStream, "the reaction", func(event *chatv1.EventEnvelope) bool {
		return event.GetReactionChanged().GetMessageId() == seen.GetId()
	}).GetReactionChanged()
	if changed.GetReaction() != like || changed.GetUserId() != reader.id || changed.GetRemoved() {
		t.Fatal("ReactionChanged did not contain the added reaction")
	}

	newest, err := messages.ListMessages(senderCtx, historyRequest)
	requireCode(t, "ListMessages first page", err, codes.OK)
	items := newest.GetMessages()
	nextPageToken := newest.GetPageInfo().GetNextPageToken()
	if len(items) != 1 || items[0].GetId() != seen.GetId() || nextPageToken == "" {
		t.Fatal("ListMessages did not return the newest message and next page token")
	}
	if items[0].GetReadAt() == nil || !items[0].GetReadAt().AsTime().Equal(read.GetReadAt().AsTime()) {
		t.Fatal("ListMessages did not return the persisted read timestamp")
	}
	if stored := items[0].GetReactions(); len(stored) != 1 || stored[0].GetReaction() != like || stored[0].GetUserId() != reader.id {
		t.Fatalf("ListMessages returned unexpected reactions: %v", stored)
	}

	older, err := messages.ListMessages(senderCtx, &chatv1.ListMessagesRequest{
		DialogId: dialogID, PageSize: 1, PageToken: nextPageToken,
	})
	requireCode(t, "ListMessages second page", err, codes.OK)
	if items := older.GetMessages(); len(items) != 1 || items[0].GetId() != unseen.GetId() || items[0].GetReadAt() != nil {
		t.Fatalf("ListMessages did not preserve the unread first message: %v", items)
	}
	if older.GetPageInfo().GetNextPageToken() != "" {
		t.Fatal("ListMessages returned a page token after the last message")
	}

	const idle = chatv1.PresenceStatus_PRESENCE_STATUS_IDLE
	state, err := presence.SetStatus(readerCtx, &chatv1.SetStatusRequest{Status: idle})
	requireCode(t, "SetStatus", err, codes.OK)
	if state.GetUserId() != reader.id || state.GetStatus() != idle {
		t.Fatal("SetStatus did not return the chosen status")
	}
	receive(t, senderStream, "reader's idle presence", func(event *chatv1.EventEnvelope) bool {
		user := event.GetPresenceChanged().GetUser()
		return user.GetId() == reader.id && user.GetStatus() == idle
	})

	cancelReader()
	offline := receive(t, senderStream, "reader's offline presence", func(event *chatv1.EventEnvelope) bool {
		user := event.GetPresenceChanged().GetUser()
		return user.GetId() == reader.id && user.GetStatus() == chatv1.PresenceStatus_PRESENCE_STATUS_OFFLINE
	}).GetPresenceChanged().GetUser()
	if offline.GetLastSeenAt() == nil {
		t.Fatal("Offline presence did not include the reader's last seen time")
	}
}

func connect(t *testing.T) (*grpc.ClientConn, context.Context) {
	t.Helper()
	target := os.Getenv("CHAT_TEST_GRPC_TARGET")
	if target == "" {
		t.Skip("set CHAT_TEST_GRPC_TARGET to run E2E tests against a server backed by a test database")
	}

	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("create gRPC client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return conn, ctx
}

type testAccount struct {
	id       string
	username string
	password string
	token    string
}

func register(t *testing.T, ctx context.Context, auth chatv1.AuthServiceClient) testAccount {
	t.Helper()
	suffix := accountSuffix()
	username := "e2e_" + suffix
	// 72 Unicode characters and more than 72 bytes.
	password := strings.Repeat("я", 72-len(suffix)) + suffix
	response, err := auth.Register(ctx, &chatv1.RegisterRequest{Username: username, Password: password})
	requireCode(t, "Register", err, codes.OK)
	account := testAccount{
		id: response.GetUser().GetId(), username: username, password: password, token: response.GetAccessToken(),
	}
	if account.id == "" || account.token == "" {
		t.Fatal("Register did not return the user ID and access token")
	}
	return account
}

func accountSuffix() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
}

func withToken(ctx context.Context, token string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
}

func subscribe(t *testing.T, ctx context.Context, events chatv1.EventServiceClient) (chatv1.EventService_SubscribeEventsClient, context.CancelFunc) {
	t.Helper()
	streamCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	stream, err := events.SubscribeEvents(streamCtx, &chatv1.SubscribeEventsRequest{})
	requireCode(t, "SubscribeEvents", err, codes.OK)
	if _, err := stream.Header(); err != nil {
		t.Fatalf("wait for SubscribeEvents readiness: %v", err)
	}
	return stream, cancel
}

func receive(t *testing.T, stream chatv1.EventService_SubscribeEventsClient, description string, match func(*chatv1.EventEnvelope) bool) *chatv1.EventEnvelope {
	t.Helper()
	for {
		event, err := stream.Recv()
		if err != nil {
			t.Fatalf("wait for %s: %v", description, err)
		}
		if match(event) {
			return event
		}
	}
}

func requireCode(t *testing.T, call string, err error, want codes.Code) {
	t.Helper()
	if got := status.Code(err); got != want {
		t.Fatalf("%s returned %s, want %s (error: %v)", call, got, want, err)
	}
}
