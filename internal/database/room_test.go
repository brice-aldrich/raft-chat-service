package database

import (
	"context"
	"raft-chat-service/ent"
	"raft-chat-service/gen/grpc/chat"
	"raft-chat-service/internal/database/connection"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestCreateRoomUnit(t *testing.T) {
	conn, err := connection.NewSQLite(t.Context())
	require.NoError(t, err)

	defer func() {
		err := conn.Close()
		require.NoError(t, err)
	}()

	ops := New(conn)

	// Used so rapid doesn't generate duplicate names when running through iterations
	// This is needed because names on a schema level are unique
	usedRoomNames := map[string]struct{}{}

	t.Run("handles errFailedToCreateRoom", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			err := ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				_, err := ops.CreateRoom(ctx, tx, &chat.Room{
					Name:        rapid.StringN(101, 200, -1).Draw(t, "name"), // forces an error because name exceeds MaxLen(100)
					Description: rapid.Ptr(rapid.StringN(20, 200, -1), true).Draw(t, "description"),
				})

				return err
			})
			require.Error(t, err)
			require.Contains(t, err.Error(), errFailedToCreateRoom.Error())
		})
	})

	t.Run("handles happy path", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			err := ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				name := rapid.StringN(5, 50, -1).Filter(func(s string) bool {
					_, used := usedRoomNames[s]
					return !used
				}).Draw(t, "name")
				usedRoomNames[name] = struct{}{}

				description := rapid.Ptr(rapid.StringN(20, 200, -1), true).Draw(t, "description")

				_, err := ops.CreateRoom(ctx, tx, &chat.Room{
					Name:        name,
					Description: description,
				})

				return err
			})
			require.NoError(t, err)
		})
	})
}

func TestGetRoomsUnit(t *testing.T) {
	conn, err := connection.NewSQLite(t.Context())
	require.NoError(t, err)

	defer func() {
		err := conn.Close()
		require.NoError(t, err)
	}()

	ops := New(conn)

	// Used so rapid doesn't generate duplicate names when running through iterations
	// This is needed because names on a schema level are unique
	usedRoomNames := map[string]struct{}{}

	seedRooms := func(t *rapid.T) []*chat.Room {
		var rooms []*chat.Room
		for range 25 {
			err = ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				name := rapid.StringN(5, 50, -1).Filter(func(s string) bool {
					_, used := usedRoomNames[s]
					return !used
				}).Draw(t, "name")
				usedRoomNames[name] = struct{}{}

				description := rapid.Ptr(rapid.StringN(20, 200, -1), true).Draw(t, "description")

				room, err := ops.CreateRoom(ctx, tx, &chat.Room{
					Name:        name,
					Description: description,
				})
				rooms = append(rooms, room)

				return err
			})
			require.NoError(t, err)
		}
		return rooms
	}

	cleanRooms := func(t *rapid.T) {
		err = ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
			_, err := tx.Room.Delete().Exec(ctx)
			return err
		})
		require.NoError(t, err)
	}

	t.Run("handles errFailedToDecodeCursor", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			err := ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				_, _, err := ops.GetRooms(ctx, tx, &chat.GetRoomsRequest{
					Cursor: rapid.Ptr(rapid.String(), false).Draw(t, "invalidCursor"),
				})
				return err
			})
			require.Error(t, err)
			require.Contains(t, err.Error(), errFailedToDecodeCursor.Error())
		})
	})

	t.Run("handles happy path - first request, no cursor", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			cleanRooms(t)
			seededRooms := seedRooms(t)

			_ = ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				rooms, cursor, err := ops.GetRooms(ctx, tx, &chat.GetRoomsRequest{})
				require.NoError(t, err)

				// Cursor assertions
				require.NotNil(t, cursor)
				assert.Equal(t, int32(2), cursor.TotalPages) // Default limit is 20, we seeded 25 rooms, so we should have 2 pages
				assert.Equal(t, int32(1), cursor.CurrentPage)
				assert.Equal(t, int32(25), cursor.TotalCount)

				// Rooms assertions
				require.Len(t, rooms, 20)

				// Get the last 20 of seeded rooms, which would be the latest
				expectedRooms := seededRooms[len(seededRooms)-20:]
				for i, room := range rooms {
					assert.Equal(t, expectedRooms[len(expectedRooms)-1-i].Uuid, room.Uuid)
					assert.Equal(t, expectedRooms[len(expectedRooms)-1-i].Name, room.Name)
					assert.Equal(t, expectedRooms[len(expectedRooms)-1-i].Description, room.Description)
				}

				return err
			})
		})
	})

	t.Run("handles happy path - with desc order pagination", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			cleanRooms(t)
			seededRooms := seedRooms(t)

			_ = ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				var limit int32 = 1

				rooms, cursor, err := ops.GetRooms(ctx, tx, &chat.GetRoomsRequest{
					Limit: &limit,
				})
				require.NoError(t, err)

				// Cursor assertions
				require.NotNil(t, cursor)
				assert.Equal(t, int32(25), cursor.TotalPages) // Changes the limit to 1, so we should have 25 pages
				assert.Equal(t, int32(1), cursor.CurrentPage)
				assert.Equal(t, int32(25), cursor.TotalCount)

				// Messages assertions
				require.Len(t, rooms, 1)
				assert.Equal(t, rooms[0], seededRooms[len(seededRooms)-1])
				seededRooms = seededRooms[:len(seededRooms)-1]

				i := 2
				for cursor != nil {
					encodedCursor, err := CursorEncode(cursor)
					require.NoError(t, err)

					rooms, cursor, err = ops.GetRooms(ctx, tx, &chat.GetRoomsRequest{
						Cursor: &encodedCursor,
					})
					require.NoError(t, err)

					if cursor == nil {
						assert.Equal(t, int32(25), int32(i-1))
						break
					}

					assert.Equal(t, int32(25), cursor.TotalPages) // Changes the limit to 1, so we should have 25 pages
					assert.Equal(t, int32(i), cursor.CurrentPage)
					assert.Equal(t, int32(25), cursor.TotalCount)

					require.Len(t, rooms, 1)
					assert.Equal(t, rooms[0], seededRooms[len(seededRooms)-1])
					seededRooms = seededRooms[:len(seededRooms)-1]

					i++
				}
				return err
			})
		})
	})

	t.Run("handles happy path - with asc order pagination", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			cleanRooms(t)
			seededRooms := seedRooms(t)

			_ = ops.GetConnection().WithTx(context.Background(), func(ctx context.Context, tx *ent.Tx) error {
				var limit int32 = 1

				rooms, cursor, err := ops.GetRooms(ctx, tx, &chat.GetRoomsRequest{
					Limit: &limit,
					OrderBy: &chat.GetRoomsRequest_OrderBy{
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
				require.Len(t, rooms, 1)
				assert.Equal(t, rooms[0], seededRooms[0])
				seededRooms = seededRooms[1:]

				i := 2
				for cursor != nil {
					encodedCursor, err := CursorEncode(cursor)
					require.NoError(t, err)

					rooms, cursor, err = ops.GetRooms(ctx, tx, &chat.GetRoomsRequest{
						Cursor: &encodedCursor,
					})
					require.NoError(t, err)

					if cursor == nil {
						assert.Equal(t, int32(25), int32(i-1))
						break
					}

					assert.Equal(t, int32(25), cursor.TotalPages) // Changes the limit to 1, so we should have 25 pages
					assert.Equal(t, int32(i), cursor.CurrentPage)
					assert.Equal(t, int32(25), cursor.TotalCount)

					require.Len(t, rooms, 1)
					assert.Equal(t, rooms[0], seededRooms[0])
					seededRooms = seededRooms[1:]

					i++
				}
				return err
			})
		})
	})
}
