package storage

// Azure error responses are only embedded into diagnostic errors, so a small
// cap prevents a malicious or malfunctioning upstream from forcing large
// buffered strings. List responses are bounded more generously because XML
// enumerations can legitimately contain many blobs. Object GET/PUT streams are
// intentionally buffered end-to-end by the Provider contract and are governed
// by upload/object-size policy, not by these HTTP diagnostic caps.
const (
	maxAzureErrorResponseBodyBytes int64 = 64 << 10
	maxAzureListResponseBodyBytes  int64 = 8 << 20
)
