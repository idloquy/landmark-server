package database

import (
	"crypto/rand"

	"github.com/google/uuid"
)

func newMarkGroupID() MarkGroupID {
	return uuid.New()
}

func newEditToken() EditToken {
	var token [32]byte
	rand.Read(token[:])
	return EditToken(token)
}
