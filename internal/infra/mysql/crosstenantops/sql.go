package crosstenantops

const (
	ticketColumns = `id, scope_id, actor_id, source_tenant, target_tenant,
		resource_type, action, risk_level, status,
		approved_by, approved_at, expires_at, used_at,
		trace_id, reason, created_at`

	queryHasApprovedTicket = `
		SELECT EXISTS (
			SELECT 1 FROM ` + "`cross_tenant_operations`" + ` t
			WHERE t.actor_id = ?
			  AND (? IS NULL OR t.target_tenant = ?)
			  AND (? = '' OR t.resource_type = ?)
			  AND (? = '' OR t.action = ?)
			  AND t.status = 'approved'
			  AND t.expires_at > NOW()
		)`

	queryGetByID = `
		SELECT ` + ticketColumns + `
		FROM ` + "`cross_tenant_operations`" + ` WHERE id = ?`

	queryInsert = `
		INSERT INTO ` + "`cross_tenant_operations`" + `
			(id, scope_id, actor_id, source_tenant, target_tenant,
			 resource_type, action, risk_level, status,
			 approved_by, approved_at, expires_at, used_at,
			 trace_id, reason, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	queryApprove = `
		UPDATE ` + "`cross_tenant_operations`" + `
		SET status = 'approved', approved_by = ?, approved_at = NOW(6)
		WHERE id = ? AND status = 'pending'`

	queryReject = `
		UPDATE ` + "`cross_tenant_operations`" + `
		SET status = 'rejected', reason = ?
		WHERE id = ? AND status = 'pending'`

	queryMarkUsed = `
		UPDATE ` + "`cross_tenant_operations`" + `
		SET status = 'used', used_at = NOW(6)
		WHERE id = ? AND status = 'approved'`

	queryListByActor = `
		SELECT ` + ticketColumns + `
		FROM ` + "`cross_tenant_operations`" + `
		WHERE actor_id = ?
		  AND (? = '' OR status = ?)
		ORDER BY created_at DESC`

	queryListByScope = `
		SELECT ` + ticketColumns + `
		FROM ` + "`cross_tenant_operations`" + `
		WHERE scope_id = ?
		ORDER BY created_at DESC`
)
