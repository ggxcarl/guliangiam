package notificationproviders

import "github.com/guliangiam/guliangiam/internal/transport/http/route"

func Routes() []route.Definition {
	return []route.Definition{
		{
			Method:      "GET",
			Pattern:     "/api/v1/notification-providers",
			OperationID: "ListNotificationProviders",
			Summary:     "List notification providers",
			Permission:  "notification-providers:read",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "POST",
			Pattern:     "/api/v1/notification-providers",
			OperationID: "CreateNotificationProvider",
			Summary:     "Create notification provider",
			Permission:  "notification-providers:write",
			Surface:     route.SurfaceManagement,

			SuccessStatus: 201,
		},
		{
			Method:      "GET",
			Pattern:     "/api/v1/notification-providers/{id}",
			OperationID: "GetNotificationProvider",
			Summary:     "Get notification provider detail",
			Permission:  "notification-providers:read",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "PATCH",
			Pattern:     "/api/v1/notification-providers/{id}",
			OperationID: "PatchNotificationProvider",
			Summary:     "Patch notification provider",
			Permission:  "notification-providers:write",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "DELETE",
			Pattern:     "/api/v1/notification-providers/{id}",
			OperationID: "DeleteNotificationProvider",
			Summary:     "Delete notification provider",
			// PEP 按 HTTP 方法派生 delete 动作（APIAuthorizationMiddleware），
			// 与 permissions.yaml 登记的 delete 动作及内置 operator 策略对齐；
			// 仅持 :write 的 editor 角色运行期本就被拒（L6 证据：UI-016）。
			Permission: "notification-providers:delete",
			Surface:    route.SurfaceManagement,
		},
	}
}
