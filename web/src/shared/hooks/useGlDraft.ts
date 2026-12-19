import { useCallback, useEffect, useRef, useState } from "react";
import type { FormInstance } from "antd";

/**
 * Draft auto-save hook for edit forms.
 *
 * Extracts the core value prop from GlEditShell (草稿自动保存 + debounce 2s → localStorage)
 * into a reusable hook that can be consumed by ANY form — including ResourceFormPage,
 * standalone DetailPage Tabs, and future GlEditShell replacements.
 *
 * Design goals:
 *   - Tiny surface area: just (form, opts) → { hasDraft, dirty, lastSavedAt, clearDraft, bindValuesChange }
 *   - Plays nice with useUnsavedChangesGuard (route guard lives there, dirty flag drives it)
 *   - Version-aware: bumps on schema change → old drafts are discarded
 *   - Silent on errors: localStorage quota / parse failures never break the form
 */

export interface UseGlDraftOptions {
  /** localStorage key. Auto-prefixed `gl:draft:` if bare. */
  draftKey?: string;
  /** Route + entityId convenience — builds key as `gl:draft:{route}:{entityId}` */
  route?: string;
  entityId?: string;
  /** Enable/disable switch — disable in CreatePage or sensitive forms (password, MFA) */
  enable?: boolean;
  /** Debounce window in ms. Default 2000. */
  debounceMs?: number;
  /** Draft schema version. Bump to invalidate stale drafts after form-field changes. */
  version?: number;
  /** Auto-restore draft on mount. Default true. */
  autoRestore?: boolean;
  /**
   * 不写入/不恢复的字段（如 revision、凭据、密钥）。
   * 这些字段必须始终以服务端当前值为准，不能被旧草稿覆盖。
   */
  ignoreKeys?: string[];
}

export interface UseGlDraftResult {
  /** Has the form been modified since load? (drives useUnsavedChangesGuard) */
  dirty: boolean;
  /** True if we just restored a saved-from-localStorage draft on mount */
  hasDraft: boolean;
  /** Timestamp of the last successful localStorage setItem. null = never saved. */
  lastSavedAt: number | null;
  /** Clear localStorage draft + reset dirty state. Call after successful submit. */
  clearDraft: () => void;
  /**
   * Form onValuesChange handler — attach directly to <Form onValuesChange={bindValuesChange}>.
   * Debounced writes to localStorage + flips dirty flag instantly.
   */
  bindValuesChange: (changed: unknown, all: Record<string, unknown>) => void;
}

const DEFAULT_DEBOUNCE_MS = 2000;
const DEFAULT_VERSION = 1;
// 凭据字段默认不落盘（clientSecret/password/sshPassword/apiKey/privateKey/masterVerificationCode 等），
// 调用方无需逐个登记 ignoreKeys；显式 ignoreKeys 仍然叠加生效。
const SENSITIVE_KEY_PATTERN =
  /secret|password|passcode|recoveryCode|accessToken|token|credential|key$|verificationCode/i;
const SENSITIVE_HEADER_PATTERN =
  /authorization|(?:^|[-_])(?:api[-_]?key|token|secret|credential)(?:$|[-_])|^(?:cookie|set-cookie)$/i;

function isPlainObject(value: unknown): value is Record<string, unknown> {
  if (value === null || typeof value !== "object") return false;
  const proto = Object.getPrototypeOf(value) as unknown;
  return proto === Object.prototype || proto === null;
}

/** Build the resolved localStorage key from opts. Returns null when draft disabled. */
function resolveKey(opts: UseGlDraftOptions): string | null {
  if (opts.enable === false) return null;
  if (opts.draftKey) return opts.draftKey;
  const route = opts.route ?? "unknown";
  const id = opts.entityId;
  if (id === undefined || id === null || id === "") return null;
  return `gl:draft:${route}:${id}`;
}

interface DraftEnvelope {
  v: number;
  values: Record<string, unknown>;
  savedAt: number | null;
}

export function useGlDraft(
  form: FormInstance | null | undefined,
  opts: UseGlDraftOptions,
): UseGlDraftResult {
  const { debounceMs = DEFAULT_DEBOUNCE_MS, version = DEFAULT_VERSION, autoRestore = true } = opts;

  const key = resolveKey(opts);
  // 依赖以稳定字符串参与 effect，避免调用方每次渲染传入新数组导致重复恢复。
  const ignoreKeysKey = (opts.ignoreKeys ?? []).join(",");
  const stripIgnored = useCallback(
    (values: Record<string, unknown>): Record<string, unknown> => {
      const ignored = ignoreKeysKey ? ignoreKeysKey.split(",") : [];
      const strip = (input: Record<string, unknown>): Record<string, unknown> => {
        const next: Record<string, unknown> = {};
        const headerName =
          typeof input.key === "string" && "value" in input ? input.key.trim() : null;
        for (const [field, value] of Object.entries(input)) {
          if (ignored.includes(field) || field === "httpHeaders") continue;
          // HttpHeaderTable 的 { key, value } 行需要保留头名，但敏感头的值不得落盘。
          if (headerName !== null && field === "key") {
            next[field] = value;
            continue;
          }
          if (
            headerName !== null &&
            field === "value" &&
            SENSITIVE_HEADER_PATTERN.test(headerName)
          ) {
            continue;
          }
          if (SENSITIVE_KEY_PATTERN.test(field) || SENSITIVE_HEADER_PATTERN.test(field)) continue;
          next[field] = sanitize(value);
        }
        return next;
      };
      const sanitize = (value: unknown): unknown => {
        if (Array.isArray(value)) return value.map(sanitize);
        return isPlainObject(value) ? strip(value) : value;
      };
      return strip(values);
    },
    [ignoreKeysKey],
  );

  const [dirty, setDirty] = useState(false);
  const [hasDraft, setHasDraft] = useState(false);
  const [lastSavedAt, setLastSavedAt] = useState<number | null>(null);
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  // 草稿恢复只允许在同一实例上执行一次：React StrictMode 开发态会重放 mount
  // effect，第二次恢复会成为「最后写入」，覆盖 URL 预置/默认播种等后续初始化
  // （Provider 统一新建页跨类别共用草稿键时曾稳定复现该竞争）。
  const restoredSignatureRef = useRef<string | null>(null);

  // --- Mount: restore draft ------------------------------------------------
  useEffect(() => {
    if (!autoRestore || !key || !form) return;
    const restoreSignature = `${key}#v${version}#${autoRestore ? 1 : 0}`;
    if (restoredSignatureRef.current === restoreSignature) return;
    restoredSignatureRef.current = restoreSignature;
    try {
      const raw = localStorage.getItem(key);
      if (!raw) return;
      const parsed = JSON.parse(raw) as DraftEnvelope | Record<string, unknown>;
      if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
        localStorage.removeItem(key);
        return;
      }
      const legacy = !("v" in parsed);
      const env: DraftEnvelope = legacy
        ? { v: version, values: parsed, savedAt: null }
        : (parsed as DraftEnvelope);
      if (!legacy && env.v !== version) {
        // schema drifted → drop stale draft
        localStorage.removeItem(key);
        return;
      }
      if (env.values && typeof env.values === "object" && !Array.isArray(env.values)) {
        const restored = stripIgnored(env.values);
        form.setFieldsValue(restored);
        // 旧版本草稿可能已把明文凭据落盘：恢复时顺手重写为脱敏后的内容。
        if (legacy || JSON.stringify(restored) !== JSON.stringify(env.values)) {
          try {
            localStorage.setItem(key, JSON.stringify({ ...env, values: restored }));
          } catch {
            /* noop */
          }
        }
        // One-time mount restore; no dependency can change without `key` changing.
        // eslint-disable-next-line react/set-state-in-effect
        setHasDraft(true);
        // eslint-disable-next-line react/set-state-in-effect
        setLastSavedAt(env.savedAt ?? null);
      }
    } catch {
      // corrupt → silently discard
      try {
        localStorage.removeItem(key);
      } catch {
        /* noop */
      }
    }
  }, [key, version, form, autoRestore, stripIgnored]);

  // --- Lifecycle: cancel pending writes on config change or unmount --------
  useEffect(
    () => () => {
      if (debounceRef.current) {
        clearTimeout(debounceRef.current);
        debounceRef.current = null;
      }
    },
    // 这些依赖用于在草稿身份/配置变化时取消旧 timer，即使 cleanup 只操作 ref。
    // eslint-disable-next-line react/exhaustive-effect-dependencies
    [key, version, debounceMs, stripIgnored],
  );

  // --- onValuesChange handler ----------------------------------------------
  const bindValuesChange = useCallback(
    (_changed: unknown, all: Record<string, unknown>) => {
      setDirty(true);

      if (!key) return; // draft disabled → only track dirty

      // debounced write
      if (debounceRef.current) clearTimeout(debounceRef.current);
      debounceRef.current = setTimeout(() => {
        try {
          const now = Date.now();
          const env: DraftEnvelope = { v: version, values: stripIgnored(all), savedAt: now };
          localStorage.setItem(key, JSON.stringify(env));
          setHasDraft(true);
          setLastSavedAt(now);
        } catch {
          // quota exceeded, private mode, etc. — silent fail
        }
      }, debounceMs);
    },
    [key, version, debounceMs, stripIgnored],
  );

  // --- clearDraft ----------------------------------------------------------
  const clearDraft = useCallback(() => {
    if (key) {
      try {
        localStorage.removeItem(key);
      } catch {
        /* noop */
      }
    }
    if (debounceRef.current) {
      clearTimeout(debounceRef.current);
      debounceRef.current = null;
    }
    setHasDraft(false);
    setLastSavedAt(null);
    setDirty(false);
  }, [key]);

  return { dirty, hasDraft, lastSavedAt, clearDraft, bindValuesChange };
}
