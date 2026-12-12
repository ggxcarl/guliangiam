import { memo, useCallback, useEffect, useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import { AsyncSearchSelect } from "@/shared/ui/AsyncSearchSelect";
import { getOrganizationOptions, getParentMoveConstraints } from "@/shared/api/iam/organization";
import { useSessionStore } from "@/features/session/session-store";

type OrganizationSelectProps = {
  value?: string;
  onChange?: (value: string) => void;
  id?: string;
  placeholder?: string;
  ariaLabel?: string;
  style?: React.CSSProperties;
  allowClear?: boolean;
  /**
   * autoFillSessionOrg — 默认 true。
   * 当 value 为空（Create 表单初始态）且 session 已加载时，
   * 自动将当前 session 的 organization.id 作为默认值触发 onChange。
   *
   * 为什么在组件层做而不是每个 Create 页面自己初始化？
   *   → OrganizationSelect 是唯一知道"session org 是什么 + 用户有没有选过"的地方。
   *   → Create 页面只负责把 form.organizationId 传给 value，不管"从哪来"。
   *   → 一个开关 opt-out：某些页面（组织列表筛选）明确不想默认值时传 false。
   */
  autoFillSessionOrg?: boolean;
  /** 直接排除的组织 id 列表（如当前组织自身）。 */
  excludeIds?: string[];
  /**
   * 排除该组织及其全部后代（父组织选择器防环）。后代关系按选项列表的
   * parentId 链计算；列表分页之外的组织不在候选内，天然不可选。
   */
  excludeDescendantsOf?: string;
  /**
   * editOrganizationId enables parent-move governance: same-root candidates
   * only, and the selector is disabled while an ancestor policy lock forbids
   * detachment or when constraints cannot be loaded.
   */
  editOrganizationId?: string;
};

export const OrganizationSelect = memo(function OrganizationSelect({
  value,
  onChange,
  id,
  placeholder = "Select organization",
  ariaLabel,
  style,
  allowClear,
  autoFillSessionOrg = true,
  excludeIds,
  excludeDescendantsOf,
  editOrganizationId,
}: OrganizationSelectProps) {
  const constraintsQuery = useQuery({
    queryKey: ["organizations", "parent-move-constraints", editOrganizationId ?? ""],
    queryFn: () => getParentMoveConstraints(editOrganizationId!),
    enabled: Boolean(editOrganizationId),
    retry: false,
    staleTime: 30_000,
  });
  const constraints = constraintsQuery.data;
  const sameRootKey = (constraints?.treeOrganizations ?? []).map((org) => org.id).join(",");
  const sameRootIds = new Set(sameRootKey ? sameRootKey.split(",") : []);
  const governanceEnabled = Boolean(
    editOrganizationId && constraints && !constraints.allowCrossRoot,
  );
  const isOptionDisabled = (value: string) => governanceEnabled && !sameRootIds.has(value);
  const selectorDisabled = Boolean(
    editOrganizationId &&
    (constraintsQuery.isPending || constraintsQuery.isError || constraints?.parentChangeLocked),
  );

  // excludeIds 以内容而非引用参与依赖，避免父组件每次渲染传新数组导致重复加载。
  const excludeKey = (excludeIds ?? []).join(",");
  const loader = useCallback(
    async (search: string) => {
      const options = await getOrganizationOptions();
      let orgs = options;
      if (governanceEnabled && constraints?.treeOrganizations?.length) {
        const byID = new Map(options.map((org) => [org.id, org]));
        for (const org of constraints.treeOrganizations) {
          if (!byID.has(org.id)) {
            byID.set(org.id, { ...org, name: org.slug, label: org.displayName, value: org.id });
          }
        }
        orgs = Array.from(byID.values());
      }
      const excluded = new Set(excludeKey ? excludeKey.split(",") : []);
      if (excludeDescendantsOf) {
        excluded.add(excludeDescendantsOf);
        const childrenByParent = new Map<string, string[]>();
        for (const org of orgs) {
          if (!org.parentId) continue;
          const siblings = childrenByParent.get(org.parentId) ?? [];
          siblings.push(org.id);
          childrenByParent.set(org.parentId, siblings);
        }
        const queue = [excludeDescendantsOf];
        while (queue.length > 0) {
          const current = queue.shift()!;
          for (const child of childrenByParent.get(current) ?? []) {
            if (excluded.has(child)) continue;
            excluded.add(child);
            queue.push(child);
          }
        }
      }
      const filtered = orgs.filter(
        (o) =>
          !excluded.has(o.id) &&
          (!search ||
            o.slug.toLowerCase().includes(search.toLowerCase()) ||
            (o.displayName ?? "").toLowerCase().includes(search.toLowerCase())),
      );
      // label 统一为「displayName (slug)」形态；无 slug 时退化为单值。
      return filtered.map((o) => {
        const crossRoot = governanceEnabled && !sameRootIds.has(o.id);
        return {
          label:
            o.displayName && o.displayName !== o.slug
              ? `${o.displayName} (${o.slug})`
              : o.slug || o.displayName,
          value: o.id,
          disabled: crossRoot,
        };
      });
    },
    // constraints object is stable for the lifetime of the successful query;
    // sameRootKey covers content changes without a new Set each render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [
      excludeKey,
      excludeDescendantsOf,
      constraints,
      governanceEnabled,
      sameRootKey,
      editOrganizationId,
    ],
  );

  // ── 默认值自动注入 ────────────────────────────────────
  // 用 ref 确保只触发一次：首次 mount 时 value 为空 + session.org 已就绪 → 填 session org。
  // 之后用户主动清除或改选不再自动填。
  const sessionOrgId = useSessionStore((s) => s.organization?.id);
  const didAutoFill = useRef(false);

  useEffect(() => {
    if (!autoFillSessionOrg) return;
    if (didAutoFill.current) return;
    if (value) return; // 用户已经选过了
    if (!sessionOrgId) return; // session 还没 bootstrap 完成
    didAutoFill.current = true;
    onChange?.(sessionOrgId);
  }, [autoFillSessionOrg, value, sessionOrgId, onChange]);

  return (
    <AsyncSearchSelect
      value={value}
      onChange={onChange as never}
      id={id}
      placeholder={placeholder}
      ariaLabel={ariaLabel}
      style={style}
      allowClear={
        allowClear && !constraints?.parentChangeLocked && !constraints?.parentChangeRestricted
      }
      disabled={selectorDisabled}
      isOptionDisabled={editOrganizationId ? isOptionDisabled : undefined}
      loader={loader}
    />
  );
});
