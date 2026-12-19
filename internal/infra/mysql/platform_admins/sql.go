package platformadmins

const (
	platformAdminsTable      = "`platform_admins`"
	platformAdminScopesTable = "`platform_admin_scopes`"
	adminSelectColumns       = "id, user_id, created_by, is_active, created_at, updated_at, revision"
	scopeSelectColumns       = "id, platform_admin_id, scope_type, target_tenants, approved_by, approved_at, is_bootstrap, expires_at, created_at"
)

const (
	queryGetByID = `
		SELECT ` + adminSelectColumns + `
		FROM ` + platformAdminsTable + ` WHERE id = ?`

	queryGetByUserID = `
		SELECT ` + adminSelectColumns + `
		FROM ` + platformAdminsTable + ` WHERE user_id = ?`

	queryRevisionByID = `SELECT revision FROM ` + platformAdminsTable + ` WHERE id = ?`

	queryList = `
		SELECT ` + adminSelectColumns + `
		FROM ` + platformAdminsTable + `
		WHERE (? IS NULL OR is_active = ?)
		  AND (? = '' OR user_id LIKE CONCAT('%', ?, '%'))
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?`

	queryCount = `
		SELECT COUNT(*) FROM ` + platformAdminsTable + `
		WHERE (? IS NULL OR is_active = ?)
		  AND (? = '' OR user_id LIKE CONCAT('%', ?, '%'))`

	queryInsert = `
		INSERT INTO ` + platformAdminsTable + `
			(id, user_id, created_by, is_active, created_at, updated_at, revision)
		VALUES (?, ?, ?, ?, ?, ?, ?)`

	// MySQL has no UPDATE ... RETURNING. The repository reads the new revision
	// after a successful update, or classifies zero affected rows first.
	queryUpdate = `
		UPDATE ` + platformAdminsTable + `
		SET created_by = ?, is_active = ?, updated_at = ?, revision = revision + 1
		WHERE id = ? AND revision = ?`

	querySetActive = `
		UPDATE ` + platformAdminsTable + ` SET is_active = ?, updated_at = NOW() WHERE id = ?`

	queryDelete = `DELETE FROM ` + platformAdminsTable + ` WHERE id = ?`
)

const (
	// scopeValidity is the single MySQL authority for an effective scope:
	// unexpired AND (bootstrap OR approved). Keep list and Gate 7 on it verbatim.
	scopeValidity = `s.expires_at > NOW() AND (s.is_bootstrap OR s.approved_by IS NOT NULL)`

	queryGetScopeByID = `
		SELECT ` + scopeSelectColumns + `
		FROM ` + platformAdminScopesTable + ` WHERE id = ?`

	queryListScopesByAdmin = `
		SELECT ` + scopeSelectColumns + `
		FROM ` + platformAdminScopesTable + ` s
		WHERE s.platform_admin_id = ?
		  AND (? = FALSE OR ` + scopeValidity + `)
		ORDER BY s.expires_at DESC`

	queryInsertScope = `
		INSERT INTO ` + platformAdminScopesTable + `
			(id, platform_admin_id, scope_type, target_tenants, approved_by, approved_at, is_bootstrap, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

	queryApproveScope = `
		UPDATE ` + platformAdminScopesTable + `
		SET approved_by = ?, approved_at = NOW()
		WHERE id = ? AND approved_by IS NULL`

	queryDeleteScope = `DELETE FROM ` + platformAdminScopesTable + ` WHERE id = ?`

	// JSON_QUOTE turns the raw tenant UUID into a JSON string before membership
	// comparison; passing the raw UUID directly as the JSON candidate is invalid.
	queryHasActiveScopeForTenant = `
		SELECT EXISTS (
			SELECT 1 FROM ` + platformAdminScopesTable + ` s
			WHERE s.platform_admin_id = ?
			  AND ` + scopeValidity + `
			  AND (
				  s.scope_type = 'all'
				  OR (s.scope_type = 'targeted' AND JSON_CONTAINS(s.target_tenants, JSON_QUOTE(?)))
			  )
		)`
)
