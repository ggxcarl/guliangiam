package saml

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseSAMLResponseDocument_RejectsDTD locks the fail-closed XML boundary
// on the unauthenticated ACS path: SAML Responses must be DTD-free. Go's
// encoding/xml already refuses custom entities, but the explicit pre-check
// keeps that guarantee independent of stdlib behavior.
func TestParseSAMLResponseDocument_RejectsDTD(t *testing.T) {
	cases := map[string]string{
		"internal entity billion-laughs": `<?xml version="1.0"?>
<!DOCTYPE lolz [
 <!ENTITY lol "lol">
 <!ENTITY lol2 "&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;">
 <!ENTITY lol3 "&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;">
]>
<Response xmlns="urn:oasis:names:tc:SAML:2.0:protocol">&lol3;</Response>`,
		"external entity XXE": `<?xml version="1.0"?>
<!DOCTYPE foo [ <!ENTITY xxe SYSTEM "file:///etc/passwd"> ]>
<Response xmlns="urn:oasis:names:tc:SAML:2.0:protocol">&xxe;</Response>`,
		"plain doctype without entities": `<!DOCTYPE Response>
<Response xmlns="urn:oasis:names:tc:SAML:2.0:protocol"></Response>`,
		"lowercase doctype keyword": `<?xml version="1.0"?><!doctype response>
<Response xmlns="urn:oasis:names:tc:SAML:2.0:protocol"></Response>`,
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := parseSAMLResponseDocument(doc)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "DTD")
		})
	}
}

// TestParseSAMLResponseDocument_AcceptsPlainResponse ensures the DTD guard
// does not reject ordinary DTD-less SAML documents.
func TestParseSAMLResponseDocument_AcceptsPlainResponse(t *testing.T) {
	doc := strings.TrimSpace(`<?xml version="1.0" encoding="UTF-8"?>
<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol"
  xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="_r1" Version="2.0">
  <saml:Issuer>https://idp.example</saml:Issuer>
</samlp:Response>`)
	_, root, err := parseSAMLResponseDocument(doc)
	require.NoError(t, err)
	assert.Equal(t, "Response", root.Tag)
}
