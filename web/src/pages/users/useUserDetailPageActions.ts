/**
 * UserDetailPage 的页面控制器 hook。
 *
 * 从 UserDetailPage.tsx 拆分而来，把「页面可编辑状态 + 8 个 mutation +
 * 全部提交/identity/role/group 处理器 + user → state 同步」收敛到一处，
 * 让页面组件退化为纯布局控制器（与 `useUserDetailPageQueries` 对称）。
 *
 * 所有分支、提示文案、失效 query key 与默认值均与原实现保持一致。
 */
import { useCallback, useLayoutEffect, useState } from "react";
import { App } from "antd";
import type { FormInstance } from "antd";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import { useTranslation } from "react-i18next";
import {
  deleteUser,
  recognizeUserIdentityDocument,
  replaceUserGroupMemberships,
  replaceUserIdentities,
  replaceUserMfaMethods,
  replaceUserRoleBindings,
  updateUser,
  updateUserCollections,
  updateUserCredentials,
  updateUserPreferredMfa,
  updateUserProfile,
  verifyIdentification,
  type AddressItem,
  type ConsentRecordItem,
  type FaceIdItem,
  type IdentityDocumentType,
  type ManagedAccountItem,
  type ProductInfoItem,
  type UserCollectionsPayload,
  type UserDetail,
} from "@/shared/api/iam/user";
import { socialAuthorize } from "@/shared/api/iam/auth";
import { HttpError, isHttpError } from "@/shared/api/http";
import { serverErrorMessage } from "@/shared/lib/server-error";
import { buildIdvReturnUrl, CloudAuthMetaError, collectMetaInfo } from "@/shared/lib/cloudauth-sdk";
import { idvPendingStorageKey, useIdvPendingPolling } from "@/shared/hooks/useIdvPendingPolling";
import { useSessionStore } from "@/features/session/session-store";
import {
  clearTouchedFields,
  invalidateProfileIdentityCaches,
  publishProfileSync,
  useProfileIdentitySync,
} from "@/features/profile/profile-sync";
import {
  buildCredentialsPayload,
  buildCustomProperties,
  buildIdentities,
  buildProfileFormValues,
  buildUserFormValues,
  buildUserSettingsPayload,
  buildUserUpdatePayload,
  hasCredentialChanges,
  hasUserSettingsChanges,
  hasUserUpdateChanges,
  validateCustomProperties,
} from "./user-detail-payload";
import { toGroupMembershipItems, toIdentityItems, toRoleBindingItems } from "./user-detail-helpers";
import type {
  CredentialsFormValues,
  GroupListItem,
  IdentityFormItem,
  NewIdentityValues,
  ProfileFormValues,
  RoleOption,
  UserDetailFormValues,
} from "./tabs/types";

type UseUserDetailPageActionsParams = {
  id: string | undefined;
  user: UserDetail | undefined;
  roleOptions: RoleOption[] | undefined;
  groupList: GroupListItem[] | undefined;
  /**
   * 详情页的纯路径（`/users/:organizationName/:userName`，不含 query/hash）。
   *
   * 阿里云托管页完成后按 returnUrl 回跳；官方解析不接受 query/hash，且带 `?tab=`
   * 会把导航状态写进厂商链接，因此由页面把路由参数拼成纯路径传进来。
   */
  returnPath: string;
  /**
   * 页面唯一的表单实例。
   *
   * 所有可编辑 Tab 共用这一个实例（Tab 内只渲染 Form.Item，不再各自包 <form>），
   * 这样页头的保存按钮、草稿自动保存与「保存后回显」都只作用于同一份值；
   * 同一时刻只有一个 Tab 挂载（Tabs destroyOnHidden），校验范围自然收敛到当前 Tab。
   */
  form: FormInstance<UserDetailFormValues>;
  /** False for ordinary users:write roles; never submit the legacy admin flag. */
  canAdminUsers: boolean;
};

const EMPTY_NEW_IDENTITY: NewIdentityValues = {
  providerId: "",
  identityType: "",
  subject: "",
  providerAccount: "",
};

/** 页头保存可能触达的接口阶段；顺序即提交顺序（profile 自增 revision，必须排在 users 之后）。 */
type SaveStage = "users" | "profile" | "collections" | "credentials";

/** 串行保存中至少一个较早阶段已成功，后续阶段失败，需要刷新已落库部分。 */
class UserRevisionJumpError extends HttpError {
  constructor(message: string) {
    super(412, undefined, message);
    this.name = "UserRevisionJumpError";
  }
}

class UserSaveStageError extends Error {
  readonly stage: SaveStage;
  readonly plan: SaveStage[];
  readonly revision: number;

  constructor(
    message: string,
    stage: SaveStage,
    plan: SaveStage[],
    revision: number,
    options?: ErrorOptions,
  ) {
    super(message, options);
    this.name = "UserSaveStageError";
    this.stage = stage;
    this.plan = plan;
    this.revision = revision;
  }
}

type SaveVariables = {
  userId: string;
  organizationId: string | undefined;
  baselineUser: UserDetail | undefined;
  startRevision: number;
  plan: SaveStage[];
  values: UserDetailFormValues;
  collections: UserCollectionsPayload;
  customProperties: NonNullable<ProfileFormValues["properties"]>;
  editorSignature: string;
};

type FailedSave = {
  userId: string;
  editorSignature: string;
  plan: SaveStage[];
  stage: SaveStage;
  revision: number;
  baselineUser: UserDetail | undefined;
  values: UserDetailFormValues;
  collections: UserCollectionsPayload;
  customProperties: NonNullable<ProfileFormValues["properties"]>;
};

/** Normalized collection payload. Secrets are omitted so the backend keeps the
 * stored value; all other fields are sent as-is (full replacement). */
function usersWriteSignature(values: UserDetailFormValues, canAdminUsers: boolean): string {
  const updateValues = canAdminUsers ? values : { ...values, isAdmin: undefined };
  const { revision: _revision, ...fields } = buildUserUpdatePayload(updateValues, undefined);
  return JSON.stringify(fields);
}

function buildCollectionsPayload(state: {
  addresses: AddressItem[];
  managedAccounts: ManagedAccountItem[];
  faceIds: FaceIdItem[];
  cart: ProductInfoItem[];
  applicationScopes: ConsentRecordItem[];
}): UserCollectionsPayload {
  return {
    addresses: state.addresses.map((item) => ({
      id: item.id,
      countryCode: item.countryCode,
      province: item.province,
      city: item.city,
      district: item.district,
      postalCode: item.postalCode,
      street: item.street,
      details: item.details,
      region: item.region,
      isDefault: item.isDefault,
    })),
    managedAccounts: state.managedAccounts.map((item) => ({
      application: item.application,
      username: item.username,
      signinUrl: item.signinUrl,
      passwordSet: item.passwordSet,
      passwordMasked: item.passwordMasked,
      ...(item.password ? { password: item.password } : {}),
    })),
    faceIds: state.faceIds,
    cart: state.cart,
    applicationScopes: state.applicationScopes,
  };
}

export function useUserDetailPageActions({
  id,
  user,
  roleOptions,
  groupList,
  returnPath,
  form,
  canAdminUsers,
}: UseUserDetailPageActionsParams) {
  const navigate = useNavigate();
  const { message } = App.useApp();
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const sessionAccountId = useSessionStore((state) => state.account?.id);
  const impersonatedUserId = useSessionStore((state) => state.impersonatedUser?.id);

  const reportMutationError = (error: unknown, fallbackKey: string) => {
    if (isHttpError(error) && error.status === 401) return;
    message.error(serverErrorMessage(error, t, fallbackKey));
  };

  // ResourceFormPage owns the 422 field mapping so every form shares one
  // resolver; this helper only keeps the mutation rejection intact.
  const submitWithFieldErrors = async (operation: () => Promise<unknown>) => {
    await operation();
  };

  // ─── Sub-form states ───────────────────────────────────────
  const [addresses, setAddresses] = useState<AddressItem[]>([]);
  const [managedAccounts, setManagedAccounts] = useState<ManagedAccountItem[]>([]);
  const [applicationScopes, setApplicationScopes] = useState<ConsentRecordItem[]>([]);
  const [cart, setCart] = useState<ProductInfoItem[]>([]);
  const [faceIds, setFaceIds] = useState<FaceIdItem[]>([]);
  const [identities, setIdentities] = useState<IdentityFormItem[]>([]);
  const [customProperties, setCustomProperties] = useState<
    NonNullable<ProfileFormValues["properties"]>
  >([]);
  const [syncedUser, setSyncedUser] = useState<typeof user>(undefined);
  // The AntD form is an external store: the reconciliation block below only
  // decides the snapshot to adopt and stores the command here. A layout effect
  // replays it after commit (UI-011), so form subscribers are never updated
  // while UserDetailPage is still rendering.
  type PendingFormSyncValues = Parameters<FormInstance<UserDetailFormValues>["setFieldsValue"]>[0];
  const [formSyncRequest, setFormSyncRequest] = useState<{
    reset: boolean;
    values: PendingFormSyncValues;
    touchedNames: string[];
  } | null>(null);
  // A later save stage failed after earlier stages committed. Refreshing the
  // aggregate is still necessary for revision/list caches, but replaying any
  // refresh snapshot into the form would erase the failed stage's unsaved
  // edits. Keep preserving until a successful save or explicit reset clears it;
  // a single snapshot guard is insufficient when query invalidation produces
  // multiple authoritative responses.
  const [preserveAfterStageFailureFor, setPreserveAfterStageFailureFor] = useState<string>();
  const preserveAfterStageFailure = preserveAfterStageFailureFor === user?.id;
  const [formBaselineUser, setFormBaselineUser] = useState<UserDetail | undefined>(undefined);
  const effectiveBaselineUser = formBaselineUser?.id === user?.id ? formBaselineUser : undefined;
  const [externalSyncUserId, setExternalSyncUserId] = useState<string>();
  const externalSyncPending = externalSyncUserId === user?.id;
  const [preservedSubresourcesFor, setPreservedSubresourcesFor] = useState<string>();
  const preserveSubresources = preservedSubresourcesFor === user?.id;
  const [acceptNextSnapshotFor, setAcceptNextSnapshotFor] = useState<string>();
  const [submittedEditorSignature, setSubmittedEditorSignature] = useState<string>();
  const [committedUsersWrite, setCommittedUsersWrite] = useState<{
    userId: string;
    signature: string;
  }>();
  const [failedSave, setFailedSave] = useState<FailedSave>();

  const [baselineUserId, setBaselineUserId] = useState<string>();
  if (user?.id && baselineUserId !== user.id) {
    setBaselineUserId(user.id);
    setFormBaselineUser(undefined);
    setExternalSyncUserId(undefined);
    setPreservedSubresourcesFor(undefined);
    setAcceptNextSnapshotFor(undefined);
    setSubmittedEditorSignature(undefined);
    setCommittedUsersWrite(undefined);
    setFailedSave(undefined);
    setPreserveAfterStageFailureFor(undefined);
  }

  const isOwnSession = Boolean(user?.id && (impersonatedUserId ?? sessionAccountId) === user.id);
  useProfileIdentitySync({
    userId: user?.id,
    queryClient,
    form,
    onExternalChange: () => {
      // A collection-only write keeps the parent revision unchanged. It must
      // not erase the submission signature or a retry checkpoint: an delayed
      // GET at the same revision still belongs to the same optimistic-lock
      // generation. A genuinely higher revision is handled by the snapshot
      // comparison and stale-save guard, not by clearing state here.
      setExternalSyncUserId(user?.id);
      setPreservedSubresourcesFor(user?.id);
    },
    includeSession: isOwnSession,
  });

  // ─── Editable identity state ───────────────────────────────
  const [addIdentityVisible, setAddIdentityVisible] = useState(false);
  const [newIdentity, setNewIdentity] = useState<NewIdentityValues>(EMPTY_NEW_IDENTITY);

  // ─── Editable role/group state ─────────────────────────────
  const [addRoleVisible, setAddRoleVisible] = useState(false);
  const [selectedRoleId, setSelectedRoleId] = useState<string>("");
  const [roleSavePending, setRoleSavePending] = useState(false);
  const [addGroupVisible, setAddGroupVisible] = useState(false);
  const [selectedGroupId, setSelectedGroupId] = useState<string>("");
  const [groupSavePending, setGroupSavePending] = useState(false);

  // ─── Hosted IDV challenge state ────────────────────────────
  // 发起成功 = 拿到厂商托管页；`idvChallenge` 驱动轮询，`idvQrVisible` 只驱动弹窗：
  // 操作员关掉弹窗不等于放弃核验，轮询仍要把结果刷回 isVerified。
  const [idvChallenge, setIdvChallenge] = useState<
    { verificationId: string; redirectUrl: string } | undefined
  >(undefined);
  const [idvQrVisible, setIdvQrVisible] = useState(false);
  const [idvCollecting, setIdvCollecting] = useState(false);

  useIdvPendingPolling({
    userId: id,
    organizationId: user?.organizationId,
    verificationId: idvChallenge?.verificationId,
    onSettled: (status) => {
      setIdvChallenge(undefined);
      setIdvQrVisible(false);
      if (status === "approved") message.success(t("verifyIdSuccess"));
      else message.error(t("verifyIdFailed"));
    },
  });

  const closeIdvQr = () => setIdvQrVisible(false);

  // ─── Sync user data to forms (split into focused effects) ────

  const hasNonFormDraft = useCallback(
    (baseline: UserDetail | undefined): boolean => {
      if (!baseline) return false;
      const currentCollections = JSON.stringify(
        buildCollectionsPayload({ addresses, managedAccounts, faceIds, cart, applicationScopes }),
      );
      const baselineCollections = JSON.stringify(
        buildCollectionsPayload({
          addresses: baseline.addresses ?? [],
          managedAccounts: baseline.managedAccounts ?? [],
          faceIds: baseline.faceIds ?? [],
          cart: baseline.cart ?? [],
          applicationScopes: baseline.applicationScopes ?? [],
        }),
      );
      return (
        currentCollections !== baselineCollections ||
        JSON.stringify(customProperties) !== JSON.stringify(buildCustomProperties(baseline.profile))
      );
    },
    [addresses, managedAccounts, faceIds, cart, applicationScopes, customProperties],
  );

  // Sync every editable field from user data into the single page form.
  // Profile values are a subset of the user form values, so a shallow merge is
  // enough and keeps last-fetch data authoritative after each refetch.
  // The reconciliation decision and non-Form state adoption happen in this
  // render-phase block; the actual AntD store writes are queued and flushed by
  // the layout effect below (UI-011). Doing this only for a new user object
  // avoids replaying the form when a Form-external draft changes local state.

  // Sync sub-resource arrays, custom properties and identities from user data.
  // These own-state adjustments run during render (React's documented
  // alternative to syncing external data into state from an effect), so no
  // extra render pass is triggered.
  if (user && user !== syncedUser) {
    const userChanged = syncedUser?.id !== user.id;
    setSyncedUser(user);
    // At most one form reconciliation command per incoming user object; the
    // later clean-snapshot branch replaces the route-change command when it
    // reaches the same decision.
    let formWrite: {
      reset: boolean;
      values: PendingFormSyncValues;
      touchedNames: string[];
    } | null = null;
    if (userChanged) {
      // Route reuse must never preserve user A's touched fields or drafts for B.
      // The form reset/write itself runs in the post-commit layout effect.
      const nextValues = { ...buildUserFormValues(user), ...buildProfileFormValues(user) };
      formWrite = {
        reset: true,
        values: nextValues,
        touchedNames: Object.keys(nextValues),
      };
      setFormBaselineUser(user);
      setExternalSyncUserId(undefined);
      setPreservedSubresourcesFor(undefined);
      setAcceptNextSnapshotFor(undefined);
      setSubmittedEditorSignature(undefined);
      setPreserveAfterStageFailureFor(undefined);
      setAddresses(user.addresses ?? []);
      setManagedAccounts(user.managedAccounts ?? []);
      setApplicationScopes(user.applicationScopes ?? []);
      setCart(user.cart ?? []);
      setFaceIds(user.faceIds ?? []);
      setCustomProperties(buildCustomProperties(user.profile));
      setIdentities(buildIdentities(user));
    }
    const currentRevision = effectiveBaselineUser?.revision || 0;
    const revisionChanged = currentRevision !== 0 && currentRevision !== user.revision;
    const staleSnapshot = currentRevision > user.revision;
    const hasDraft = form.isFieldsTouched() || hasNonFormDraft(effectiveBaselineUser);
    const currentSignature = JSON.stringify({
      values: form.getFieldsValue(true),
      collections: buildCollectionsPayload({
        addresses,
        managedAccounts,
        faceIds,
        cart,
        applicationScopes,
      }),
      customProperties,
    });
    const editorChangedAfterSubmit =
      submittedEditorSignature !== undefined && currentSignature !== submittedEditorSignature;
    const ownObservedRevision = effectiveBaselineUser?.revision === user.revision;
    const forceAccept =
      acceptNextSnapshotFor === user.id && !editorChangedAfterSubmit && ownObservedRevision;
    const pendingOwnSnapshot =
      (acceptNextSnapshotFor === user.id || preserveAfterStageFailure) && ownObservedRevision;
    const preserveDraft =
      staleSnapshot ||
      editorChangedAfterSubmit ||
      (!forceAccept &&
        hasDraft &&
        (preserveAfterStageFailure ||
          externalSyncPending ||
          preserveSubresources ||
          revisionChanged));
    if (staleSnapshot) {
      // An HTTP-cached or overlapping GET must not roll back the authoritative
      // revision returned by a successful write.
    } else if (pendingOwnSnapshot) {
      // The write response proved this exact revision belongs to our save.
      // Adopt full server metadata without replaying over newer local edits.
      setFormBaselineUser(user);
    }
    if (!preserveDraft && !staleSnapshot) {
      const values = { ...buildUserFormValues(user), ...buildProfileFormValues(user) };
      formWrite = {
        reset: userChanged,
        values,
        touchedNames: Object.keys(values),
      };
      setFormBaselineUser(user);
      setExternalSyncUserId(undefined);
      setAcceptNextSnapshotFor(undefined);
      setSubmittedEditorSignature(undefined);
    }
    // During an external refresh, unsaved non-Form editors must survive. A
    // clean form adopts the aggregate and clears the one-snapshot preserve
    // marker; explicit reset/success paths also clear it from their handlers.
    if (!preserveDraft) {
      setAddresses(user.addresses ?? []);
      setManagedAccounts(user.managedAccounts ?? []);
      setApplicationScopes(user.applicationScopes ?? []);
      setCart(user.cart ?? []);
      setFaceIds(user.faceIds ?? []);
      setCustomProperties(buildCustomProperties(user.profile));
      setIdentities(buildIdentities(user));
      if (preserveSubresources) setPreservedSubresourcesFor(undefined);
    }
    if (formWrite) setFormSyncRequest(formWrite);
  }

  // Replay the reconciled snapshot into the AntD store only after commit.
  // Layout timing keeps adopted values settled before paint and before
  // discrete user events / `act()` assertions observe the form; the effect
  // only touches the external form, so it never cascades component state.
  useLayoutEffect(() => {
    if (!formSyncRequest) return;
    if (formSyncRequest.reset) form.resetFields();
    form.setFieldsValue(formSyncRequest.values);
    clearTouchedFields(form, formSyncRequest.touchedNames);
  }, [form, formSyncRequest]);

  // ─── Mutations ─────────────────────────────────────────────

  // ─── 页面保存：跨 Tab 汇总 ────────────────────────────────
  //
  // 所有可编辑 Tab 共用同一个 Form 实例；Tab 因 destroyOnHidden 卸载时 antd 默认
  // preserve 保留字段值，因此整份 store 始终包含所有已访问 Tab 的改动。
  // 保存计划 = 当前 Tab 的主阶段（保持 basic/account 必发 PATCH+PUT 的原有语义）
  // + 其他阶段中确实有改动的部分，避免「在 Profile 保存只发 PUT /profile」把
  // Basic/凭据 的改动静默丢弃。users → profile → credentials 的顺序不可打乱：
  // PUT /profile 会自增 revision，先 PUT 会让 PATCH 的乐观锁校验 409。
  const stageLabelKey: Record<SaveStage, string> = {
    users: "resource:user.tabs.basic",
    profile: "resource:user.tabs.profile",
    collections: "resource:user.assetsSection",
    credentials: "resource:user.tabs.credentials",
  };

  const collectionsPayload = () =>
    buildCollectionsPayload({
      addresses,
      managedAccounts,
      faceIds,
      cart,
      applicationScopes,
    });

  const noteWriteRevision = (
    userId: string,
    previousRevision: number,
    nextRevision: number,
    expectedIncrement: 0 | 1,
  ): boolean => {
    const expected = previousRevision + expectedIncrement;
    if (nextRevision !== expected) return false;
    setFormBaselineUser((current) =>
      current?.id === userId && (current.revision || 0) <= expected
        ? { ...current, revision: expected }
        : current,
    );
    return true;
  };

  const requestBaselineUser = (base: UserDetail | undefined): UserDetail | undefined => {
    if (!base) return base;
    // Only the snapshot accepted into this editor may supply its precondition.
    // An unaccepted higher GET revision is deliberately not absorbed here: it
    // must trigger the stale-draft guard before any write.
    return base.revision > 0 ? base : { ...base, revision: 0 };
  };

  const collectionsBaseline = user
    ? JSON.stringify(
        buildCollectionsPayload({
          addresses: user.addresses ?? [],
          managedAccounts: user.managedAccounts ?? [],
          faceIds: user.faceIds ?? [],
          cart: user.cart ?? [],
          applicationScopes: user.applicationScopes ?? [],
        }),
      )
    : "";

  const saveAllMutation = useMutation({
    mutationFn: async ({
      userId,
      organizationId,
      baselineUser,
      startRevision,
      plan,
      values,
      collections,
      customProperties: submittedCustomProperties,
      editorSignature,
    }: SaveVariables) => {
      // 三个端点各自独立，无法共享事务。这里记录失败所在阶段：首段（users）失败
      // 直接抛出原始错误以保留 422 字段映射；后续段失败则重新拉取用户，让界面
      // 展示「已经落库的部分」，并用一条明确的提示说明保存只完成了一部分。
      let stage: SaveStage = plan[0] ?? "users";
      let completedStages = 0;
      let writeRevision = startRevision;
      setSubmittedEditorSignature(editorSignature);
      try {
        for (const current of plan) {
          stage = current;
          if (current === "users") {
            const updateValues = canAdminUsers ? values : { ...values, isAdmin: undefined };
            const payload = buildUserUpdatePayload(updateValues, baselineUser);
            if (payload.revision !== undefined) payload.revision = writeRevision;
            const nextRevision = await updateUser(userId, payload, organizationId);
            if (nextRevision !== undefined) {
              if (!noteWriteRevision(userId, writeRevision, nextRevision, 1)) {
                throw new UserRevisionJumpError("user revision jumped after PATCH");
              }
              writeRevision = nextRevision;
            }
            setCommittedUsersWrite({
              userId,
              signature: usersWriteSignature(values, canAdminUsers),
            });
          } else if (current === "profile") {
            const payload = buildUserSettingsPayload(values, submittedCustomProperties);
            const nextRevision = await updateUserProfile(
              userId,
              { ...payload, revision: writeRevision || undefined },
              organizationId,
            );
            if (nextRevision !== undefined) {
              if (!noteWriteRevision(userId, writeRevision, nextRevision, 1)) {
                throw new UserRevisionJumpError("user revision jumped after profile update");
              }
              writeRevision = nextRevision;
            }
          } else if (current === "collections") {
            const nextRevision = await updateUserCollections(userId, collections, organizationId);
            if (nextRevision !== undefined) {
              if (!noteWriteRevision(userId, writeRevision, nextRevision, 0)) {
                throw new UserRevisionJumpError("user revision jumped after collections update");
              }
              writeRevision = nextRevision;
            }
          } else {
            const result = await updateUserCredentials(
              userId,
              buildCredentialsPayload(values),
              organizationId,
            );
            if (result.revision !== undefined) {
              if (!noteWriteRevision(userId, writeRevision, result.revision, 1)) {
                throw new UserRevisionJumpError("user revision jumped after credentials update");
              }
              writeRevision = result.revision;
            }
          }
          completedStages += 1;
        }
        return { userId, plan };
      } catch (error) {
        // A response revision outside the expected chain means another writer
        // may have advanced the aggregate. Refresh even when this was the
        // first stage: the request may have committed before the anomaly.
        if (error instanceof UserRevisionJumpError) {
          throw new UserSaveStageError(
            `${t("resource:user.saveUserFailed")}: ${t(stageLabelKey[stage])}`,
            stage,
            plan,
            writeRevision,
            { cause: error },
          );
        }
        // 首个阶段失败时没有任何部分写入：保留原始 HttpError 供表单做字段映射，
        // 也不触发详情重取。只有后续阶段失败才包装为「部分保存」错误。
        if (completedStages === 0) throw error;
        if (stage === "users") throw error;
        throw new UserSaveStageError(
          `${t("resource:user.saveUserFailed")}: ${t(stageLabelKey[stage])}`,
          stage,
          plan,
          writeRevision,
          { cause: error },
        );
      }
    },
    onError: (error, variables) => {
      // 第一阶段失败时没有任何部分写入，不能重拉详情覆盖用户仍在编辑的表单；
      // 只有后续阶段失败（前面的阶段已落库）才刷新实际结果。
      if (!(error instanceof UserSaveStageError)) return;
      setFailedSave({
        userId: variables.userId,
        editorSignature: variables.editorSignature,
        plan: error.plan,
        stage: error.stage,
        revision: error.revision,
        baselineUser: variables.baselineUser,
        values: variables.values,
        collections: variables.collections,
        customProperties: variables.customProperties,
      });
      setPreserveAfterStageFailureFor(variables.userId);
      queryClient.invalidateQueries({ queryKey: ["user"] });
      queryClient.invalidateQueries({ queryKey: ["users"] });
    },
    onSuccess: ({ userId, plan }) => {
      setFailedSave((current) => (current?.userId === userId ? undefined : current));
      setPreserveAfterStageFailureFor((current) => (current === userId ? undefined : current));
      if (userId === user?.id) {
        setExternalSyncUserId(undefined);
        setPreservedSubresourcesFor(undefined);
        setAcceptNextSnapshotFor(userId);
        form.setFieldsValue({ rotateAccessSecret: false });
      }
      const credentialsOnly = plan.length === 1 && plan[0] === "credentials";
      message.success(credentialsOnly ? t("resource:user.credentialsUpdated") : t("updateSuccess"));
      publishProfileSync(userId);
      void invalidateProfileIdentityCaches(queryClient, { includeSession: isOwnSession });
    },
  });

  const verifyIdMutation = useMutation({
    mutationFn: async () => {
      // 后端对 metaInfo / returnUrl 双 fail-closed（缺失即 400），所以必须先采集
      // CloudAuth SDK 的 metaInfo 再发请求；采集失败在本地拦截，不发空 body。
      setIdvCollecting(true);
      try {
        const metaInfo = await collectMetaInfo();
        return await verifyIdentification(id!, user?.organizationId, {
          metaInfo,
          returnUrl: buildIdvReturnUrl(returnPath),
        });
      } finally {
        setIdvCollecting(false);
      }
    },
    onSuccess: (ticket) => {
      const redirectUrl = ticket?.data?.redirectUrl;
      if (redirectUrl) {
        const verificationId = ticket?.data?.verificationId;
        if (verificationId && id)
          window.localStorage.setItem(idvPendingStorageKey(id), verificationId);
        // 管理端是操作员的桌面：不 `location.assign` 把页面甩走，改弹二维码让本人手机扫码。
        setIdvChallenge(verificationId ? { verificationId, redirectUrl } : undefined);
        setIdvQrVisible(true);
        queryClient.invalidateQueries({ queryKey: ["user"] });
        return;
      }
      if (ticket && ticket.status !== "verified") {
        message.success(t("verifyIdPending"));
      } else {
        message.success(t("verifyIdSuccess"));
      }
      queryClient.invalidateQueries({ queryKey: ["user"] });
      queryClient.invalidateQueries({ queryKey: ["users"] });
    },
    onError: (error) => {
      // SDK 侧失败（加载超时/全局缺失）不是后端拒绝，厂商文案会误导用户重试。
      if (error instanceof CloudAuthMetaError) {
        message.error(t("verifyIdMetaFailed"));
        return;
      }
      reportMutationError(error, "verifyIdFailed");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: () => deleteUser(id!, user?.organizationId),
    onSuccess: () => {
      message.success(t("common:deleted"));
      queryClient.invalidateQueries({ queryKey: ["users"] });
      queryClient.invalidateQueries({ queryKey: ["user"] });
      navigate("/users");
    },
    onError: (error) => reportMutationError(error, "common:deleteFailed"),
  });

  const identityMutation = useMutation({
    mutationFn: (items: IdentityFormItem[]) => replaceUserIdentities(id!, toIdentityItems(items)),
    onSuccess: () => {
      message.success(t("resource:user.identitiesUpdated"));
      queryClient.invalidateQueries({ queryKey: ["user"] });
    },
    onError: (error) => {
      reportMutationError(error, "resource:user.updateIdentitiesFailed");
      // 失败后回拉服务端真值，避免表单停留在未落库的乐观状态。
      queryClient.invalidateQueries({ queryKey: ["user"] });
    },
  });

  const mfaMutation = useMutation({
    mutationFn: (variables: {
      items: { methodType: string; enabled: boolean; displayName?: string }[];
      /** One-time step-up proof required for destructive replacements. */
      stepUpChallengeId?: string;
    }) =>
      replaceUserMfaMethods(
        id!,
        user?.revision ?? 0,
        variables.items,
        user?.organizationId,
        variables.stepUpChallengeId,
      ),
    onSuccess: () => {
      message.success(t("updateSuccess"));
      queryClient.invalidateQueries({ queryKey: ["user"] });
    },
    onError: (error) => reportMutationError(error, "common:saveFailed"),
  });

  const preferredMfaMutation = useMutation({
    mutationFn: (mfaType: string) => updateUserPreferredMfa(id!, { mfaType }, user?.organizationId),
    onSuccess: () => {
      message.success(t("resource:user.preferredMfaUpdated"));
      queryClient.invalidateQueries({ queryKey: ["user"] });
    },
    onError: (error) => reportMutationError(error, "resource:user.setPreferredMfaFailed"),
  });

  // ─── Access Secret 轮换（独立按钮触发，不再走表单 Switch）────────────────
  // 轮换成功后端一次性返回新 key/secret，保存在本地 state 供凭证 Tab 展示；
  // 旧 secret 在 AccessSecretGracePeriod（30 分钟）内仍可通过 prev hash 校验。
  const [rotatedSecret, setRotatedSecret] = useState<{
    accessKey: string;
    accessSecret: string;
  } | null>(null);
  const rotateSecretMutation = useMutation({
    mutationFn: () =>
      updateUserCredentials(id!, { rotateAccessSecret: true }, user?.organizationId),
    onSuccess: (result) => {
      if (result?.accessKey && result?.accessSecret) {
        setRotatedSecret({ accessKey: result.accessKey, accessSecret: result.accessSecret });
      }
      message.success(t("resource:user.secretRotated", "Access secret rotated"));
      queryClient.invalidateQueries({ queryKey: ["user"] });
      queryClient.invalidateQueries({ queryKey: ["users"] });
    },
    onError: (error) => reportMutationError(error, "resource:user.secretRotateFailed"),
  });
  const dismissRotatedSecret = () => setRotatedSecret(null);

  // ─── Identity document OCR ────────────────────────────────
  const recognizeDocumentMutation = useMutation({
    mutationFn: ({
      documentType,
      file,
      side,
    }: {
      documentType: IdentityDocumentType;
      file: File;
      side?: "front" | "back";
    }) => recognizeUserIdentityDocument(id!, { documentType, file, side }, user?.organizationId),
    onSuccess: (fields) => {
      // 需求 7：OCR 识别出的全部身份字段回填对应表单项；OCR 未返回值时保留原值。
      form.setFieldsValue({
        realName: fields.fullName ?? form.getFieldValue("realName"),
        idCardType: fields.idType ?? form.getFieldValue("idCardType"),
        idCard: fields.idNumber ?? form.getFieldValue("idCard"),
        gender: fields.gender ?? form.getFieldValue("gender"),
        birthday: fields.birthday ?? form.getFieldValue("birthday"),
        issuingAuthority: fields.issuingAuthority ?? form.getFieldValue("issuingAuthority"),
        idCardExpiry: fields.validTo ?? form.getFieldValue("idCardExpiry"),
      });
      message.success(t("resource:user.documentRecognized", "Document recognized"));
    },
    onError: (error) => reportMutationError(error, "resource:user.documentRecognizeFailed"),
  });

  // ─── Save handlers ─────────────────────────────────────────
  //
  // 页面共用一个 Form 实例；Tabs destroyOnHidden 只挂载当前 Tab，但 antd 默认
  // preserve 会把卸载字段的值留在 store 里，所以 `getFieldsValue(true)` 能读到
  // 所有已访问 Tab 的改动。PUT /profile 是全量替换（缺省字段会被清空），必须从
  // 整份 store 取值；payload 装配函数按白名单挑字段，不会把别的 Tab 字段带进
  // 不属于它的接口。
  const readAllValues = (): UserDetailFormValues =>
    form.getFieldsValue(true) as UserDetailFormValues;

  /** 当前 Tab 的主阶段固定执行，其余阶段只在整份 store 里确实有改动时补发。 */
  const resolveSavePlan = (always: SaveStage | null, values: UserDetailFormValues): SaveStage[] => {
    const updateValues = canAdminUsers ? values : { ...values, isAdmin: undefined };
    const signature = usersWriteSignature(values, canAdminUsers);
    const baseline = requestBaselineUser(effectiveBaselineUser);
    const alreadyCommittedUsers =
      committedUsersWrite !== undefined &&
      user?.id !== undefined &&
      committedUsersWrite.userId === user.id &&
      committedUsersWrite.signature === signature;
    const usersDirty =
      hasUserUpdateChanges(buildUserUpdatePayload(updateValues, baseline)) &&
      !alreadyCommittedUsers;
    const settingsDirty = hasUserSettingsChanges(values, customProperties, baseline);
    const credentialsDirty = hasCredentialChanges(values, user);
    const collectionsDirty = collectionsBaseline !== JSON.stringify(collectionsPayload());
    const plan: SaveStage[] = [];
    if ((always === "users" && !alreadyCommittedUsers) || usersDirty) plan.push("users");
    if (always === "users" || always === "profile" || settingsDirty) plan.push("profile");
    if (collectionsDirty) plan.push("collections");
    if (always === "credentials" || credentialsDirty) plan.push("credentials");
    return plan;
  };

  const runPageSave = (always: SaveStage | null, submitted?: CredentialsFormValues) => {
    const currentValues = readAllValues();
    const currentSignature = JSON.stringify({
      values: currentValues,
      collections: collectionsPayload(),
      customProperties,
    });
    const retry =
      user?.id && failedSave?.userId === user.id && failedSave.editorSignature === currentSignature
        ? failedSave
        : undefined;
    const values = retry?.values ?? currentValues;
    const hasDraft = form.isFieldsTouched() || hasNonFormDraft(effectiveBaselineUser);
    const currentRevision = retry?.revision ?? effectiveBaselineUser?.revision ?? 0;
    if (
      hasDraft &&
      currentRevision !== undefined &&
      user?.revision !== undefined &&
      user.revision > currentRevision &&
      !(preserveAfterStageFailure && currentRevision === user.revision)
    ) {
      setFailedSave(undefined);
      message.error(t("common:serverError.preconditionFailed"));
      return Promise.resolve(false);
    }
    if (submitted?.newPassword && submitted.newPassword !== submitted.confirmPassword) {
      message.error(t("resource:user.validation.passwordMismatch"));
      return Promise.resolve(false);
    }
    const plan = retry
      ? retry.plan.slice(Math.max(0, retry.plan.indexOf(retry.stage)))
      : resolveSavePlan(always, values);
    if (plan.length === 0) {
      setFailedSave(undefined);
      message.info(t("resource:user.noChanges", "No changes to save"));
      return Promise.resolve(true);
    }
    if (plan.includes("profile") && !ensureCustomPropertiesValid()) {
      return Promise.resolve(false);
    }
    if (!user?.id) return Promise.resolve(false);
    const editorSignature = JSON.stringify({
      values,
      collections: collectionsPayload(),
      customProperties,
    });
    const saveVariables: SaveVariables = {
      userId: user.id,
      organizationId: user.organizationId,
      baselineUser: retry?.baselineUser ?? requestBaselineUser(effectiveBaselineUser),
      startRevision: retry?.revision ?? effectiveBaselineUser?.revision ?? 0,
      plan,
      values: { ...values },
      collections: retry?.collections ?? collectionsPayload(),
      customProperties: retry?.customProperties ?? customProperties,
      editorSignature,
    };
    return submitWithFieldErrors(() => saveAllMutation.mutateAsync(saveVariables));
  };

  const handleReset = () => {
    if (!user) return;
    setPreserveAfterStageFailureFor(undefined);
    setExternalSyncUserId(undefined);
    setPreservedSubresourcesFor(undefined);
    setCommittedUsersWrite(undefined);
    setFailedSave(undefined);
    setSubmittedEditorSignature(undefined);
    setFormBaselineUser(user);
    form.resetFields();
    form.setFieldsValue({ ...buildUserFormValues(user), ...buildProfileFormValues(user) });
    setCustomProperties(buildCustomProperties(user.profile));
    setAddresses(user.addresses ?? []);
    setManagedAccounts(user.managedAccounts ?? []);
    setApplicationScopes(user.applicationScopes ?? []);
    setCart(user.cart ?? []);
    setFaceIds(user.faceIds ?? []);
  };

  // 自定义属性不在 Form 内，validateFields 覆盖不到；保存前显式校验，
  // 避免空键/重复键/保留键被静默丢弃或互相覆盖。
  const ensureCustomPropertiesValid = () => {
    const errorKey = validateCustomProperties(customProperties);
    if (errorKey) {
      message.error(t(`resource:user.properties.${errorKey}`));
      return false;
    }
    return true;
  };

  const handleMainSave = () => runPageSave("users");
  // 非表单型分区（身份 / MFA / 会话 / 资产）的保存入口：只提交确实有改动的阶段。
  const handleSectionSave = () => runPageSave(null);
  const handleCredentialsSave = (values: CredentialsFormValues) =>
    runPageSave("credentials", values);

  // ─── Identity handlers ─────────────────────────────────────

  const openAddIdentity = () => setAddIdentityVisible(true);
  const closeAddIdentity = () => {
    setAddIdentityVisible(false);
    setNewIdentity(EMPTY_NEW_IDENTITY);
  };

  const handleAddIdentity = () => {
    if (!newIdentity.providerId || !newIdentity.identityType || !newIdentity.subject) {
      message.warning(t("resource:user.identityRequired"));
      return;
    }
    const updated = [
      ...identities,
      {
        ...newIdentity,
        linkedAt: new Date().toISOString(),
      },
    ];
    setIdentities(updated);
    identityMutation.mutate(updated);
    closeAddIdentity();
  };

  const handleDeleteIdentity = (index: number) => {
    const updated = identities.filter((_, i) => i !== index);
    setIdentities(updated);
    identityMutation.mutate(updated);
  };

  const handleLinkIdentity = async (providerId: string) => {
    try {
      const result = await socialAuthorize({
        providerId,
        organizationSlug: user?.organizationId ?? undefined,
        state: `link:${id}:${providerId}`,
      });
      window.location.href = result.redirectUrl;
    } catch {
      message.error(t("linkIdentityFailed"));
    }
  };

  // ─── Role/Group handlers ───────────────────────────────────

  const openAddRole = () => setAddRoleVisible(true);
  const closeAddRole = () => {
    setAddRoleVisible(false);
    setSelectedRoleId("");
  };

  const openAddGroup = () => setAddGroupVisible(true);
  const closeAddGroup = () => {
    setAddGroupVisible(false);
    setSelectedGroupId("");
  };

  const handleAddRole = async () => {
    if (!selectedRoleId || roleSavePending) return;
    const currentBindings = user?.roleBindings ?? [];
    const alreadyBound = currentBindings.some(
      (rb) => rb.roleId === selectedRoleId || rb.id === selectedRoleId,
    );
    if (alreadyBound) {
      message.warning(t("resource:user.roleAlreadyAssigned", "Role already assigned"));
      return;
    }
    const roleName =
      roleOptions?.find((r) => r.id === selectedRoleId)?.displayName ?? selectedRoleId;
    const updated = [...currentBindings, { roleId: selectedRoleId, roleName }];
    setRoleSavePending(true);
    try {
      await replaceUserRoleBindings(id!, toRoleBindingItems(updated), user?.organizationId);
      message.success(t("updateSuccess"));
      await queryClient.invalidateQueries({ queryKey: ["user"] });
      closeAddRole();
    } catch (error) {
      reportMutationError(error, "common:saveFailed");
    } finally {
      setRoleSavePending(false);
    }
  };

  const handleRemoveRole = (roleId: string) => {
    const updated = (user?.roleBindings ?? []).filter(
      (rb) => rb.roleId !== roleId && rb.id !== roleId,
    );
    replaceUserRoleBindings(id!, toRoleBindingItems(updated), user?.organizationId)
      .then(() => {
        message.success(t("updateSuccess"));
        queryClient.invalidateQueries({ queryKey: ["user"] });
        return undefined;
      })
      .catch((error) => reportMutationError(error, "common:saveFailed"));
  };

  const handleAddGroup = async () => {
    if (!selectedGroupId || groupSavePending) return;
    const currentMemberships = user?.groupMemberships ?? [];
    const alreadyMember = currentMemberships.some(
      (gm) => gm.groupId === selectedGroupId || gm.id === selectedGroupId,
    );
    if (alreadyMember) {
      message.warning(t("resource:user.alreadyGroupMember", "Already a member of this group"));
      return;
    }
    const groupName =
      groupList?.find((g) => g.id === selectedGroupId)?.displayName ?? selectedGroupId;
    const updated = [...currentMemberships, { groupId: selectedGroupId, groupName }];
    setGroupSavePending(true);
    try {
      await replaceUserGroupMemberships(id!, toGroupMembershipItems(updated), user?.organizationId);
      message.success(t("updateSuccess"));
      await queryClient.invalidateQueries({ queryKey: ["user"] });
      // 组详情页缓存 members：用户侧改组必须同时失效 ["groups"]/["group"]。
      await queryClient.invalidateQueries({ queryKey: ["groups"] });
      await queryClient.invalidateQueries({ queryKey: ["group"] });
      closeAddGroup();
    } catch (error) {
      reportMutationError(error, "common:saveFailed");
    } finally {
      setGroupSavePending(false);
    }
  };

  const handleRemoveGroup = (groupId: string) => {
    const updated = (user?.groupMemberships ?? []).filter(
      (gm) => gm.groupId !== groupId && gm.id !== groupId,
    );
    replaceUserGroupMemberships(id!, toGroupMembershipItems(updated), user?.organizationId)
      .then(() => {
        message.success(t("updateSuccess"));
        queryClient.invalidateQueries({ queryKey: ["user"] });
        // 组详情页缓存 members：用户侧改组必须同时失效 ["groups"]/["group"]。
        queryClient.invalidateQueries({ queryKey: ["groups"] });
        queryClient.invalidateQueries({ queryKey: ["group"] });
        return undefined;
      })
      .catch((error) => reportMutationError(error, "common:saveFailed"));
  };

  return {
    // single page form instance (shared with every editable tab)
    form,
    // sub-resource state
    addresses,
    setAddresses,
    managedAccounts,
    setManagedAccounts,
    applicationScopes,
    setApplicationScopes,
    cart,
    setCart,
    faceIds,
    setFaceIds,
    identities,
    customProperties,
    setCustomProperties,
    // identity modal
    addIdentityVisible,
    newIdentity,
    setNewIdentity,
    openAddIdentity,
    closeAddIdentity,
    // role/group modals
    addRoleVisible,
    selectedRoleId,
    setSelectedRoleId,
    roleSavePending,
    openAddRole,
    closeAddRole,
    addGroupVisible,
    selectedGroupId,
    setSelectedGroupId,
    groupSavePending,
    openAddGroup,
    closeAddGroup,
    // mutations
    saveAllMutation,
    verifyIdMutation,
    // hosted IDV challenge
    idvQrVisible,
    idvQrUrl: idvChallenge?.redirectUrl ?? "",
    idvCollecting,
    closeIdvQr,
    deleteMutation,
    mfaMutation,
    preferredMfaMutation,
    recognizeDocumentMutation,
    rotateSecretMutation,
    rotatedSecret,
    dismissRotatedSecret,
    // handlers
    handleReset,
    handleMainSave,
    handleSectionSave,
    handleCredentialsSave,
    handleAddIdentity,
    handleDeleteIdentity,
    handleLinkIdentity,
    handleAddRole,
    handleRemoveRole,
    handleAddGroup,
    handleRemoveGroup,
  };
}

export type UserDetailPageActions = ReturnType<typeof useUserDetailPageActions>;
