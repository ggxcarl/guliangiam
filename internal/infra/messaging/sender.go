package messaging

import (
	domainverifications "github.com/guliangiam/guliangiam/internal/domain/verifications"
)

type EmailSender = domainverifications.EmailSender

type SmsSender = domainverifications.SmsSender

// maxMessagingResponseBodyBytes bounds synchronous SMS/verification vendor
// JSON and provider error responses.
const maxMessagingResponseBodyBytes int64 = 1 << 20
