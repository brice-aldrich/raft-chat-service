package database

import (
	"context"
	"raft-chat-service/ent"
	"raft-chat-service/gen/grpc/chat"
	"raft-chat-service/internal/database/connection"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestCreateMessageUnit(t *testing.T) {
	conn, err := connection.NewSQLite(t.Context())
	require.NoError(t, err)

	defer func() {
		err := conn.Close()
		require.NoError(t, err)
	}()

	ops := New(conn)

	// Seed Room
	var roomUUID string
	err = ops.GetConnection().WithTx(t.Context(), func(ctx context.Context, tx *ent.Tx) error {
		room, err := ops.CreateRoom(ctx, tx, &chat.Room{
			Name: "Test Room",
		})
		if err != nil {
			return err
		}
		roomUUID = room.Uuid
		return nil
	})
	require.NoError(t, err)

	t.Run("handles errFailedToFindRoomForSentMessage", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			err := ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				_, err := ops.CreateMessage(ctx, tx, &chat.Message{
					Name:    rapid.StringN(5, 50, -1).Draw(t, "author"),
					Content: rapid.StringN(20, 200, -1).Draw(t, "content"),
				},
					uuid.New(), // Forcing an invalid room UUID to trigger the error
				)
				return err
			})
			require.Error(t, err)
			require.Contains(t, err.Error(), errFailedToFindRoomForSentMessage.Error())
		})
	})

	t.Run("handles errFailedToCreateMessage", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			err := ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				_, err := ops.CreateMessage(ctx, tx, &chat.Message{
					Name:    rapid.StringN(101, 200, -1).Draw(t, "author"), // Forcing a validation error by exceeding MaxLen(100)
					Content: rapid.StringN(20, 200, -1).Draw(t, "content"),
				},
					uuid.MustParse(roomUUID),
				)
				return err
			})
			require.Error(t, err)
			require.Contains(t, err.Error(), errFailedToCreateMessage.Error())
		})
	})

	t.Run("handles happy path", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			var msg *chat.Message
			err := ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				var err error
				msg, err = ops.CreateMessage(ctx, tx, &chat.Message{
					Name:    rapid.StringN(5, 50, -1).Draw(t, "author"),
					Content: rapid.StringN(20, 200, -1).Draw(t, "content"),
				},
					uuid.MustParse(roomUUID),
				)
				return err
			})
			require.NoError(t, err)
			require.NotNil(t, msg)
			require.NotEmpty(t, msg.Uuid)
		})
	})
}

func TestGetMessagesUnit(t *testing.T) {
	conn, err := connection.NewSQLite(t.Context())
	require.NoError(t, err)

	defer func() {
		err := conn.Close()
		require.NoError(t, err)
	}()

	ops := New(conn)

	//  Seed Room
	var roomUUID string
	err = ops.GetConnection().WithTx(t.Context(), func(ctx context.Context, tx *ent.Tx) error {
		room, err := ops.CreateRoom(ctx, tx, &chat.Room{
			Name: "Test Room",
		})
		if err != nil {
			return err
		}
		roomUUID = room.Uuid
		return nil
	})
	require.NoError(t, err)

	seedMessages := func(t *rapid.T) []*chat.Message {
		var messages []*chat.Message
		for range 25 {
			err = ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				msg, err := ops.CreateMessage(ctx, tx, &chat.Message{
					Name:    rapid.StringN(5, 50, -1).Draw(t, "author"),
					Content: rapid.StringN(20, 200, -1).Draw(t, "content"),
				}, uuid.MustParse(roomUUID))
				if err != nil {
					return err
				}
				messages = append(messages, msg)
				return nil
			})
			require.NoError(t, err)
		}
		return messages
	}

	cleanMessages := func(t *rapid.T) {
		err = ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
			_, err := tx.Message.Delete().Exec(ctx)
			return err
		})
		require.NoError(t, err)
	}

	t.Run("handles errFailedToDecodeCursor", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			err := ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				_, _, err := ops.GetMessages(ctx, tx, &chat.GetMessagesRequest{
					RoomUuid: uuid.New().String(),
					Cursor:   rapid.Ptr(rapid.String(), false).Draw(t, "invalidCursor"),
				})
				return err
			})
			require.Error(t, err)
			require.Contains(t, err.Error(), errFailedToDecodeCursor.Error())
		})
	})

	t.Run("handles happy path - first request, no cursor", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			cleanMessages(t)
			seededMessages := seedMessages(t)

			_ = ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				messages, cursor, err := ops.GetMessages(ctx, tx, &chat.GetMessagesRequest{
					RoomUuid: roomUUID,
				})
				require.NoError(t, err)

				// Cursor assertions
				require.NotNil(t, cursor)
				assert.Equal(t, int32(2), cursor.TotalPages) // Default limit is 20, we seeded 25 messages, so we should have 2 pages
				assert.Equal(t, int32(1), cursor.CurrentPage)
				assert.Equal(t, int32(25), cursor.TotalCount)

				// Messages assertions
				require.Len(t, messages, 20)

				// Get the last 20 of seeded messages, which would be the latest
				expectedMessages := seededMessages[len(seededMessages)-20:]
				for i, msg := range messages {
					assert.Equal(t, expectedMessages[len(expectedMessages)-1-i].Uuid, msg.Uuid)
					assert.Equal(t, expectedMessages[len(expectedMessages)-1-i].Name, msg.Name)
					assert.Equal(t, expectedMessages[len(expectedMessages)-1-i].Content, msg.Content)
				}

				return err
			})
		})
	})

	t.Run("handles happy path - with desc order pagination", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			cleanMessages(t)
			seededMessages := seedMessages(t)

			_ = ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				var limit int32 = 1

				messages, cursor, err := ops.GetMessages(ctx, tx, &chat.GetMessagesRequest{
					RoomUuid: roomUUID,
					Limit:    &limit,
				})
				require.NoError(t, err)

				// Cursor assertions
				require.NotNil(t, cursor)
				assert.Equal(t, int32(25), cursor.TotalPages) // Changes the limit to 1, so we should have 25 pages
				assert.Equal(t, int32(1), cursor.CurrentPage)
				assert.Equal(t, int32(25), cursor.TotalCount)

				// Messages assertions
				require.Len(t, messages, 1)
				assert.Equal(t, messages[0], seededMessages[len(seededMessages)-1])
				seededMessages = seededMessages[:len(seededMessages)-1]

				i := 2
				for cursor != nil {
					encodedCursor, err := CursorEncode(cursor)
					require.NoError(t, err)

					messages, cursor, err = ops.GetMessages(ctx, tx, &chat.GetMessagesRequest{
						RoomUuid: roomUUID,
						Cursor:   &encodedCursor,
					})
					require.NoError(t, err)

					if cursor == nil {
						assert.Equal(t, int32(25), int32(i-1))
						break
					}

					assert.Equal(t, int32(25), cursor.TotalPages) // Changes the limit to 1, so we should have 25 pages
					assert.Equal(t, int32(i), cursor.CurrentPage)
					assert.Equal(t, int32(25), cursor.TotalCount)

					require.Len(t, messages, 1)
					assert.Equal(t, messages[0], seededMessages[len(seededMessages)-1])
					seededMessages = seededMessages[:len(seededMessages)-1]

					i++
				}
				return err
			})
		})
	})

	t.Run("handles happy path - with asc order pagination", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			cleanMessages(t)
			seededMessages := seedMessages(t)

			_ = ops.GetConnection().WithTx(t.Context(), func(ctx context.Context, tx *ent.Tx) error {
				var limit int32 = 1

				messages, cursor, err := ops.GetMessages(ctx, tx, &chat.GetMessagesRequest{
					RoomUuid: roomUUID,
					Limit:    &limit,
					OrderBy: &chat.GetMessagesRequest_OrderBy{
						Direction: chat.OrderDirection_ASC,
					},
				})
				require.NoError(t, err)

				// Cursor assertions
				require.NotNil(t, cursor)
				assert.Equal(t, int32(25), cursor.TotalPages) // Changes the limit to 1, so we should have 25 pages
				assert.Equal(t, int32(1), cursor.CurrentPage)
				assert.Equal(t, int32(25), cursor.TotalCount)

				// Messages assertions
				require.Len(t, messages, 1)
				assert.Equal(t, messages[0], seededMessages[0])
				seededMessages = seededMessages[1:]

				i := 2
				for cursor != nil {
					encodedCursor, err := CursorEncode(cursor)
					require.NoError(t, err)

					messages, cursor, err = ops.GetMessages(ctx, tx, &chat.GetMessagesRequest{
						RoomUuid: roomUUID,
						Cursor:   &encodedCursor,
					})
					require.NoError(t, err)

					if cursor == nil {
						assert.Equal(t, int32(25), int32(i-1))
						break
					}

					assert.Equal(t, int32(25), cursor.TotalPages) // Changes the limit to 1, so we should have 25 pages
					assert.Equal(t, int32(i), cursor.CurrentPage)
					assert.Equal(t, int32(25), cursor.TotalCount)

					require.Len(t, messages, 1)
					assert.Equal(t, messages[0], seededMessages[0])
					seededMessages = seededMessages[1:]

					i++
				}
				return err
			})
		})
	})
}
