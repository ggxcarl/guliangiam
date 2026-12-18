package storage

import "github.com/guliangiam/guliangiam/internal/platform/config"

// objectGetBodyLimit bounds one object buffered through the Provider.Get
// contract. The download path deliberately reuses the single operator-facing
// object-size policy STORAGE_UPLOAD_MAX_BYTES (32 MiB default): every object
// created through the product is at or below that cap, so the read bound is
// backward compatible for managed data. Legacy or out-of-band objects that
// exceed it fail closed with httpbody.ErrBodyTooLarge instead of being buffered
// without limit into memory. Streaming/range-capable downloads remain a
// separate infra follow-up.
func objectGetBodyLimit() int64 {
	return config.UploadMaxBytes()
}
