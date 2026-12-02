package debugbar

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"time"
)

// RequestIDGenerator generates unique ids for requests.
type RequestIDGenerator interface {
	Generate() string
}

// DefaultRequestIDGenerator generates time-sortable ids: a 48-bit
// millisecond timestamp followed by 80 random bits, as 32 hex characters.
type DefaultRequestIDGenerator struct{}

// Generate implements [RequestIDGenerator].
func (DefaultRequestIDGenerator) Generate() string {
	var id [16]byte
	var millis [8]byte
	binary.BigEndian.PutUint64(millis[:], uint64(time.Now().UnixMilli()))
	copy(id[:6], millis[2:])
	_, _ = rand.Read(id[6:])
	return hex.EncodeToString(id[:])
}
