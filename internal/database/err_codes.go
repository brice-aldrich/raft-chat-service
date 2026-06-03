package database

import (
	"raft-chat-service/ent"

	"google.golang.org/grpc/codes"
)

func createErrCode(err error) codes.Code {
	if ent.IsConstraintError(err) {
		return codes.AlreadyExists
	}

	if ent.IsValidationError(err) {
		return codes.InvalidArgument
	}

	return codes.Internal
}
