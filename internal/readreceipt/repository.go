package readreceipt

import (
	"context"
<<<<<<< HEAD
=======
	"encoding/json"
>>>>>>> origin/feature/message-and-event
	"time"

	"github.com/francesandprincesss/new-telegram/internal/apperror"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type GORMRepository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) *GORMRepository { return &GORMRepository{db: db} }

func (r *GORMRepository) MarkThrough(
	ctx context.Context,
	dialogID, readerID, upToMessageID uuid.UUID,
	readAt time.Time,
) (MarkResult, error) {
	var result MarkResult
	err := r.db.WithContext(ctx).Raw(`
		WITH inserted AS (
			INSERT INTO read_receipts (message_id, user_id, read_at)
			SELECT message.id, ?, ?
			FROM messages AS message
			JOIN messages AS cutoff ON cutoff.id = ? AND cutoff.dialog_id = message.dialog_id
			WHERE message.dialog_id = ? AND message.sender_id <> ?
			AND (message.created_at, message.id) <= (cutoff.created_at, cutoff.id)
			ORDER BY message.created_at, message.id
			ON CONFLICT (message_id, user_id) DO NOTHING
			RETURNING read_at
		)
		SELECT COUNT(*) AS marked_count, COALESCE(MAX(read_at),
			(SELECT read_at FROM read_receipts WHERE message_id = ? AND user_id = ?),
			CAST(? AS timestamptz)) AS read_at
		FROM inserted`,
		readerID, readAt, upToMessageID, dialogID, readerID, upToMessageID, readerID, readAt).Scan(&result).Error
	if err != nil {
		return MarkResult{}, apperror.Wrap(apperror.CodeInternal, "could not mark messages as read", err)
	}
	if result.MarkedCount == 0 {
		// A conflicting transaction can commit after the insert's snapshot.
		// Read the persisted cutoff in a fresh statement for idempotent replies.
		err := r.db.WithContext(ctx).Table("read_receipts").Select("read_at").
			Where("message_id = ? AND user_id = ?", upToMessageID, readerID).Take(&result).Error
		if err != nil {
			return MarkResult{}, apperror.Wrap(apperror.CodeInternal, "could not load read receipt", err)
		}
	}
	return result, nil
}
<<<<<<< HEAD
=======

func (r *GORMRepository) MarkMessages(
	ctx context.Context,
	dialogID, readerID uuid.UUID,
	messageIDs []uuid.UUID,
	readAt time.Time,
) (MarkResult, error) {
	var result struct {
		MarkResult
		MatchedCount int
		InsertedIDs  string
	}
	// Validate the full batch before inserting and lock receipts in the same order as MarkThrough.
	err := r.db.WithContext(ctx).Raw(`
		WITH targets AS (
			SELECT id, created_at FROM messages
			WHERE dialog_id = ? AND sender_id <> ? AND id IN ?
		), matched AS (
			SELECT COUNT(*) AS count FROM targets
		), inserted AS (
			INSERT INTO read_receipts (message_id, user_id, read_at)
			SELECT id, ?, ? FROM targets
			WHERE (SELECT count FROM matched) = ?
			ORDER BY created_at, id
			ON CONFLICT (message_id, user_id) DO NOTHING
			RETURNING message_id, read_at
		)
		SELECT (SELECT count FROM matched) AS matched_count,
			COUNT(*) AS marked_count, COALESCE(MAX(read_at), CAST(? AS timestamptz)) AS read_at,
			COALESCE(JSON_AGG(message_id ORDER BY message_id)::text, '[]') AS inserted_ids
		FROM inserted`,
		dialogID, readerID, messageIDs, readerID, readAt, len(messageIDs), readAt).Scan(&result).Error
	if err != nil {
		return MarkResult{}, apperror.Wrap(apperror.CodeInternal, "could not mark messages as read", err)
	}
	if result.MatchedCount != len(messageIDs) {
		return MarkResult{}, apperror.New(apperror.CodeInvalidArgument, "all messages must be incoming messages in this dialog")
	}
	if result.MarkedCount == 0 {
		// A concurrent insert can win after the previous statement's snapshot.
		err := r.db.WithContext(ctx).Table("read_receipts").Select("MAX(read_at) AS read_at").
			Where("user_id = ? AND message_id IN ?", readerID, messageIDs).Scan(&result.MarkResult).Error
		if err != nil {
			return MarkResult{}, apperror.Wrap(apperror.CodeInternal, "could not load read receipts", err)
		}
	} else if err := json.Unmarshal([]byte(result.InsertedIDs), &result.MarkedIDs); err != nil {
		return MarkResult{}, apperror.Wrap(apperror.CodeInternal, "could not load marked message IDs", err)
	}
	return result.MarkResult, nil
}
>>>>>>> origin/feature/message-and-event
