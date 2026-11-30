package application

import (
	"encoding/hex"

	"lukechampine.com/blake3"
)

func hashContent(content string) string {
	hash := blake3.Sum256([]byte(content))
	return hex.EncodeToString(hash[:])
}
