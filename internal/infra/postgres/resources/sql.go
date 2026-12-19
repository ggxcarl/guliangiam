package resources

const (
	// queryGetResourceByID — 占位符：id(1)、organization_id(2)。跨租户 id 与不存在同为 NotFound。
	queryGetResourceByID = `
SELECT id, organization_id, application_id, name, display_name, type, tag, file_path, file_size, mime_type,
       created_at, updated_at, revision
FROM "guliangiam".resources
WHERE id = $1::uuid AND organization_id = guliangiam.resolve_org_id($2)`

	// queryGetResourceByFilePath — exact object-key lookup for the object-read
	// PEP. publicly_referenced is true only when an organization/app branding
	// field explicitly points at this object and the resource tag is one of the
	// branding categories that may be displayed before login.
	queryGetResourceByFilePath = `
SELECT r.id, r.organization_id, r.created_by, r.application_id, r.name, r.display_name, r.type, r.tag, r.file_path,
       r.file_size, r.mime_type, r.created_at, r.updated_at, r.revision,
       (r.tag IN ('logo', 'logo-dark', 'favicon') AND (
         EXISTS (
           SELECT 1 FROM guliangiam.organizations o
           WHERE o.id = r.organization_id
             AND o.deleted_at IS NULL
             AND o.status IN ('active', 'normal')
             AND (
             (r.tag IN ('logo', 'logo-dark') AND (
               RIGHT(COALESCE(o.logo_url, ''), LENGTH('/uploads/' || r.file_path)) = '/uploads/' || r.file_path OR
               RIGHT(COALESCE(o.logo_dark_url, ''), LENGTH('/uploads/' || r.file_path)) = '/uploads/' || r.file_path
             )) OR
             (r.tag = 'favicon' AND RIGHT(COALESCE(o.favicon_url, ''), LENGTH('/uploads/' || r.file_path)) = '/uploads/' || r.file_path)
           )
         ) OR EXISTS (
           SELECT 1 FROM guliangiam.applications a
           WHERE a.organization_id = r.organization_id
             AND a.deleted_at IS NULL
             AND a.status = 'active'
             AND (
             (r.tag IN ('logo', 'logo-dark') AND RIGHT(COALESCE(a.logo, ''), LENGTH('/uploads/' || r.file_path)) = '/uploads/' || r.file_path) OR
             (r.tag = 'favicon' AND RIGHT(COALESCE(a.favicon, ''), LENGTH('/uploads/' || r.file_path)) = '/uploads/' || r.file_path)
           )
         )
       )) AS publicly_referenced
FROM "guliangiam".resources r
WHERE r.file_path = $1 AND r.organization_id = guliangiam.resolve_org_id($2)
ORDER BY r.created_at DESC
LIMIT 1`

	queryListResources = `
SELECT id, organization_id, application_id, name, display_name, type, tag, file_path, file_size, mime_type,
       created_at, updated_at, revision
FROM "guliangiam".resources
WHERE (CASE WHEN $1 = '' THEN TRUE ELSE organization_id = guliangiam.resolve_org_id($1) END)
  AND (CASE WHEN $2 = '' THEN TRUE ELSE application_id = $2::uuid END)
  AND ($3 = '' OR name ILIKE '%' || $3 || '%' OR display_name ILIKE '%' || $3 || '%')
  AND ($4 = '' OR type = $4)
  AND ($5 = '' OR tag = $5)
ORDER BY created_at DESC
LIMIT $6 OFFSET $7`

	queryCountResources = `
SELECT COUNT(*)
FROM "guliangiam".resources
WHERE (CASE WHEN $1 = '' THEN TRUE ELSE organization_id = guliangiam.resolve_org_id($1) END)
  AND (CASE WHEN $2 = '' THEN TRUE ELSE application_id = $2::uuid END)
  AND ($3 = '' OR name ILIKE '%' || $3 || '%' OR display_name ILIKE '%' || $3 || '%')
  AND ($4 = '' OR type = $4)
  AND ($5 = '' OR tag = $5)`

	queryInsertResource = `
INSERT INTO "guliangiam".resources
  (id, organization_id, created_by, application_id, name, display_name, type, tag, file_path, file_size, mime_type, created_at, updated_at, revision)
VALUES ($1::uuid,
        guliangiam.resolve_org_id($2),
        CASE WHEN $3 = '' THEN NULL ELSE $3::uuid END,
        CASE WHEN $4 = '' THEN NULL
             ELSE COALESCE(
                 (SELECT id FROM guliangiam.applications WHERE id::text = $4 OR slug = $4 LIMIT 1),
                 $4::uuid
             )
        END,
        $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`

	// queryUpdateResource — 乐观锁 + 租户谓词。organization_id 取自实体（$10）；
	// 调用方必须先做 scoped GetByID，因此 0 行语义仍是 revision 冲突。
	queryUpdateResource = `
UPDATE "guliangiam".resources
SET display_name = $1,
    type = $2,
    tag = $3,
    file_path = $4,
    file_size = $5,
    mime_type = $6,
    updated_at = $7,
    revision = revision + 1
WHERE id = $9::uuid AND revision = $8 AND organization_id = guliangiam.resolve_org_id($10) RETURNING revision`

	querySelectResourceRevision = `
SELECT revision FROM "guliangiam".resources
WHERE id = $1::uuid AND organization_id = guliangiam.resolve_org_id($2)`

	// queryDeleteResource — 占位符：id(1)、organization_id(2)。
	queryDeleteResource = `
DELETE FROM "guliangiam".resources
WHERE id = $1::uuid AND organization_id = guliangiam.resolve_org_id($2)`
)
