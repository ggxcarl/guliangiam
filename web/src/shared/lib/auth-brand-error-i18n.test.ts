import i18next from "i18next";
import { describe, expect, it } from "vitest";

import enAuth from "@/shared/i18n/locales/en/auth.json";
import zhCNAuth from "@/shared/i18n/locales/zh-CN/auth.json";
import zhTWAuth from "@/shared/i18n/locales/zh-TW/auth.json";
import { resolveBrandLoadAlert } from "./auth-brand-error";
import { HttpError } from "@/shared/api/http";

describe("brand alert translation interpolation", () => {
  it.each([
    ["en", enAuth, "HTTP 503"],
    ["zh-CN", zhCNAuth, "HTTP 503"],
    ["zh-TW", zhTWAuth, "HTTP 503"],
  ])("interpolates status and entry segments for %s", (language, resources, statusText) => {
    const instance = i18next.createInstance();
    instance.init({
      lng: language,
      fallbackLng: "en",
      resources: { [language]: { auth: resources } },
      interpolation: { escapeValue: false },
    });
    const serviceAlert = resolveBrandLoadAlert({
      error: new HttpError(503, {}),
      organization: "acme",
      application: "lims",
    });
    const serviceText = instance.t(`auth:${serviceAlert.key}`, serviceAlert.params);
    expect(serviceText).toContain(statusText);
    expect(serviceText).not.toContain("{status}");

    const missingAlert = resolveBrandLoadAlert({
      error: new HttpError(404, {}),
      organization: "acme",
      application: "lims",
    });
    const missingText = instance.t(`auth:${missingAlert.key}`, missingAlert.params);
    expect(missingText).toContain("acme");
    expect(missingText).toContain("lims");
    expect(missingText).not.toContain("{organization}");
    expect(missingText).not.toContain("{application}");
  });
});
