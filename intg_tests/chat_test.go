package intgtests

import (
	"fmt"
	"net/http"
	"os"
	"raft-chat-service/gen/rest/chat"
	"slices"
	"testing"

	"github.com/brianvoe/gofakeit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChatIntg(t *testing.T) {
	endpoint := os.Getenv("TEST_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:8088"
	}

	// Note: having a client representing each sender is kind of useless in this context, but it helps for intention.
	sender1Client, err := chat.NewClientWithResponses(endpoint)
	require.NoError(t, err)

	sender2Client, err := chat.NewClientWithResponses(endpoint)
	require.NoError(t, err)

	sender1 := gofakeit.Name()
	sender2 := gofakeit.Name()

	t.Run("handles assessment test conditions", func(t *testing.T) {
		roomUUIDs := map[string][]string{} // Map of room uuids to message uuids

		// 1. Create two chat rooms.
		for i := range 2 {
			name := fmt.Sprintf("%s_%d", gofakeit.Name(), i)
			description := gofakeit.Sentence(10)

			resp, err := sender1Client.CreateRoomWithResponse(t.Context(), chat.CreateRoomRequest{
				Name:        &name,
				Description: &description,
			})
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.StatusCode())
			require.NotNil(t, resp.JSON200)
			require.NotNil(t, resp.JSON200.Room)

			roomUUIDs[*resp.JSON200.Room.Uuid] = []string{}
		}

		// 2. Send several messages to each room from different senders.
		for range 10 {
			for roomUUID, msgUUIDs := range roomUUIDs {
				msgUUID := sendMessage(t, sender1, sender1Client, roomUUID)
				msgUUIDs = append(msgUUIDs, msgUUID)
				roomUUIDs[roomUUID] = msgUUIDs

				msgUUID = sendMessage(t, sender2, sender2Client, roomUUID)
				msgUUIDs = append(msgUUIDs, msgUUID)
				roomUUIDs[roomUUID] = msgUUIDs
			}
		}

		// This code block techincally acomplishes both with the uniqueness of UUIDs and the pre determined order.
		// 3. Retrieve messages from each room and verify they appear in order.
		// 4. Verify messages from one room don't appear in another.
		for roomUUID, msgUUIDs := range roomUUIDs {
			resp, err := sender1Client.GetMessagesWithResponse(t.Context(), roomUUID, &chat.GetMessagesParams{})
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.StatusCode())
			require.NotNil(t, resp.JSON200)
			require.NotNil(t, resp.JSON200.Messages)

			messages := *resp.JSON200.Messages
			assert.Equal(t, len(msgUUIDs), len(*resp.JSON200.Messages))

			slices.Reverse(msgUUIDs)
			for i, msgUUID := range msgUUIDs {
				assert.Equal(t, msgUUID, *messages[i].Uuid)
			}
		}

	})
}

func sendMessage(t *testing.T, senderName string, client *chat.ClientWithResponses, roomUUID string) string {
	content := gofakeit.Sentence(10)

	resp, err := client.SendMessageWithResponse(t.Context(), roomUUID, chat.SendMessageRequest{
		Name:    &senderName,
		Content: &content,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode())
	require.NotNil(t, resp.JSON200)

	return *resp.JSON200.MessageUuid
}
