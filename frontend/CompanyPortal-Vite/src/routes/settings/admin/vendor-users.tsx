import { Forbidden } from "@/components/pages/Forbidden";
import { createRoute, lazyRouteComponent } from "@tanstack/react-router";
import { protectedRoute, requirePermission } from "../../_protected";

// Page chunk loads on navigation; the loader preloads it so the guard wrapper never suspends (FE-04).
const VendorUsersPage = lazyRouteComponent(
  () => import("@/features/admin-vendor-users"),
  "VendorUsersPage",
);

export const adminVendorUsersRoute = createRoute({
  path: "/settings/admin/vendor-users",
  getParentRoute: () => protectedRoute,
  beforeLoad: requirePermission("settings.vendor-users"),
  loader: () => VendorUsersPage.preload?.(),
  component: AdminVendorUsersRouteComponent,
});

function AdminVendorUsersRouteComponent() {
  const context = adminVendorUsersRoute.useRouteContext() as { forbidden?: boolean };
  if (context.forbidden) return <Forbidden />;
  return <VendorUsersPage />;
}
