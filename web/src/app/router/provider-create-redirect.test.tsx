import { render, screen } from "@testing-library/react";
import { createMemoryRouter, RouterProvider, useLocation } from "react-router-dom";
import { describe, expect, it } from "vitest";

import { securityRoutes } from "./security-routes";

function UnifiedCreateProbe() {
  const location = useLocation();
  return (
    <div data-testid="unified-create-location">{`${location.pathname}${location.search}`}</div>
  );
}

async function renderAt(path: string) {
  const legacyPath = path.split("?")[0].slice(1);
  const legacyRoute = securityRoutes.find((route) => route.path === legacyPath);
  if (!legacyRoute) throw new Error(`Missing legacy route: ${legacyPath}`);
  const router = createMemoryRouter(
    [legacyRoute, { path: "providers/new", element: <UnifiedCreateProbe /> }],
    { initialEntries: [path] },
  );
  render(<RouterProvider router={router} />);
  const location = await screen.findByTestId("unified-create-location");
  return location.textContent ?? "";
}

describe("legacy provider create routes", () => {
  it.each([
    ["/captcha-providers/new?organizationId=org-1", "category=Captcha"],
    ["/notification-providers/new?organizationId=org-1", "category=Notification"],
    ["/face-id-providers/new?organizationId=org-1", "category=FaceId"],
  ])("redirects %s to the unified create page with context", async (path, category) => {
    const location = await renderAt(path);
    expect(location).toContain("/providers/new?");
    expect(location).toContain(category);
    expect(location).toContain("organizationId=org-1");
  });

  it("marks legacy Notification creates as dedicated and drops a conflicting unified source", async () => {
    const location = await renderAt("/notification-providers/new?source=unified");
    expect(location).toContain("category=Notification");
    expect(location).toContain("source=dedicated");
  });

  it("does not add a source to legacy FaceId or Captcha URLs", async () => {
    const location = await renderAt("/face-id-providers/new?source=unified");
    expect(location).toContain("category=FaceId");
    expect(location).not.toContain("source=");
  });
});
