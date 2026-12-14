package verifications

type ListVerificationsRequest struct {
	Page           int    `json:"page"`
	PageSize       int    `json:"pageSize"`
	OrganizationID string `json:"organizationId"`
	Type           string `json:"type"`
	Status         string `json:"status"`
	Recipient      string `json:"recipient"`
}

type SendVerificationCodeRequest struct {
	OrganizationID string `json:"organizationId"`
	// ApplicationID scopes delivery to the provider bound to the application
	// currently signing in / registering, so a tenant can route one app's SMS
	// through a dedicated provider account.
	ApplicationID string `json:"applicationId,omitempty"`
	Type          string `json:"type"`
	// Purpose identifies the public flow requesting delivery. It is normalized
	// against a closed allowlist server-side; authenticated/admin flows use
	// fixed internal purposes and never trust this field for authorization.
	Purpose      string `json:"purpose,omitempty"`
	Recipient    string `json:"recipient"`
	CaptchaToken string `json:"captchaToken,omitempty"`
	CaptchaID    string `json:"captchaId,omitempty"`
	ClientIP     string `json:"-"` // set from HTTP request, not from JSON body
}

type VerifyCodeRequest struct {
	Type      string `json:"type"`
	Recipient string `json:"recipient"`
	Code      string `json:"code"`
	// OrganizationID optionally binds verification to the issuing tenant
	// (BE-A-20). The public FE verify modal does not send it; empty keeps the
	// legacy org-agnostic behaviour.
	OrganizationID string `json:"organizationId"`
	// ApplicationID is accepted for symmetry with the send request; verification
	// itself resolves the provider from the binding recorded at send time.
	ApplicationID string `json:"applicationId,omitempty"`
	// Purpose selects the same public flow label supplied at send time. It is
	// not an authorization capability; internal flows never accept it from this
	// request type. Empty/general preserves the generic verify-modal contract.
	Purpose  string `json:"purpose,omitempty"`
	ClientIP string `json:"-"` // set from HTTP request, not from JSON body
}
