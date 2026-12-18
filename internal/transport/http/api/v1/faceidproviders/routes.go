package faceidproviders

import "github.com/guliangiam/guliangiam/internal/transport/http/route"

func Routes() []route.Definition {
	return []route.Definition{
		{
			Method:      "GET",
			Pattern:     "/api/v1/face-id-providers",
			OperationID: "ListFaceIdProviders",
			Summary:     "List face id providers",
			Permission:  "face-id-providers:read",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "POST",
			Pattern:     "/api/v1/face-id-providers",
			OperationID: "CreateFaceIdProvider",
			Summary:     "Create face id provider",
			Permission:  "face-id-providers:write",
			Surface:     route.SurfaceManagement,

			SuccessStatus: 201,
		},
		{
			Method:      "GET",
			Pattern:     "/api/v1/face-id-providers/{id}",
			OperationID: "GetFaceIdProvider",
			Summary:     "Get face id provider detail",
			Permission:  "face-id-providers:read",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "PATCH",
			Pattern:     "/api/v1/face-id-providers/{id}",
			OperationID: "PatchFaceIdProvider",
			Summary:     "Patch face id provider",
			Permission:  "face-id-providers:write",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "DELETE",
			Pattern:     "/api/v1/face-id-providers/{id}",
			OperationID: "DeleteFaceIdProvider",
			Summary:     "Delete face id provider",
			// PEP 按 HTTP 方法派生 delete 动作；对齐 permissions.yaml 与
			// 内置 operator 策略（L6 证据：UI-016）。
			Permission: "face-id-providers:delete",
			Surface:    route.SurfaceManagement,
		},
	}
}
