import { Forbidden } from "@/components/pages/Forbidden";
import { createRoute, lazyRouteComponent } from "@tanstack/react-router";
import { protectedRoute, requirePermission } from "../../_protected";

const VendorUserFormPage = lazyRouteComponent(
  () => import("@/features/admin-vendor-users"),
  "VendorUserFormPage",
);

export const adminVendorUsersNewRoute = createRoute({
  path: "/settings/admin/vendor-users/new",
  getParentRoute: () => protectedRoute,
  beforeLoad: requirePermission("settings.vendor-users"),
  loader: () => VendorUserFormPage.preload?.(),
  component: AdminVendorUsersNewRouteComponent,
});

function AdminVendorUsersNewRouteComponent() {
  const context = adminVendorUsersNewRoute.useRouteContext() as { forbidden?: boolean };
  if (context.forbidden) return <Forbidden />;
  return <VendorUserFormPage />;
}
