package database

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"raft-chat-service/ent"
	"raft-chat-service/gen/grpc/chat"
)

var (
	errFailedToDecodeCursor = errors.New("failed to decode cursor for pagination")
)

// row is a union of paginate-able tables
type row interface {
	*ent.Room | *ent.Message
}

// request is a union of all the requests that support pagination
type request interface {
	*chat.GetRoomsRequest | *chat.GetMessagesRequest
}

// Cursor is a structure representing the cursor in context of pagination
type Cursor[R row, RQ request] struct {
	LastRow     R
	OrigReq     RQ
	TotalCount  int32
	TotalPages  int32
	CurrentPage int32
}

// newCursor returns the cursor used to retrieve the next list of items for pagination
func newCursor[R row, RQ request](lastRow R, req RQ, totalCount, limit int) *Cursor[R, RQ] {

	return &Cursor[R, RQ]{
		LastRow:     lastRow,
		OrigReq:     req,
		TotalCount:  int32(totalCount),
		TotalPages:  calculateTotalPages(totalCount, limit),
		CurrentPage: 1,
	}
}

// cursorEncode marshals the cursor to JSON and returns the base64 encoding
// Note: One caveat to this aproach is the cursor string can grow quite large if the original request or the last row contains a lot of data.
// To solve this in a real application you could assign a uuid as the cursor and cache the metadata somewhere.
func CursorEncode[R row, RQ request](c *Cursor[R, RQ]) (string, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return "", err
	}

	return base64.URLEncoding.EncodeToString(data), nil
}

// cursorDecode decodes the cursor string from base64 and unmarshals it into the cursor struct
func cursorDecode[R row, RQ request](s string) (*Cursor[R, RQ], error) {
	data, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}

	var c Cursor[R, RQ]
	if err = json.Unmarshal(data, &c); err != nil {
		return nil, err
	}

	return &c, nil
}

func calculateTotalPages(totalCount, limit int) int32 {
	if totalCount == 0 {
		return 0
	}

	if totalCount%limit == 0 {
		return int32(totalCount) / int32(limit)
	}

	return int32(totalCount)/int32(limit) + 1
}
