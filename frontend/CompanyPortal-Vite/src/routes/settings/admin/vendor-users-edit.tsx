import { Forbidden } from "@/components/pages/Forbidden";
import { createRoute, lazyRouteComponent } from "@tanstack/react-router";
import { protectedRoute, requirePermission } from "../../_protected";

const VendorUserFormPage = lazyRouteComponent(
  () => import("@/features/admin-vendor-users"),
  "VendorUserFormPage",
);

export const adminVendorUsersEditRoute = createRoute({
  path: "/settings/admin/vendor-users/$id",
  getParentRoute: () => protectedRoute,
  beforeLoad: requirePermission("settings.vendor-users"),
  loader: () => VendorUserFormPage.preload?.(),
  component: AdminVendorUsersEditRouteComponent,
});

function AdminVendorUsersEditRouteComponent() {
  const context = adminVendorUsersEditRoute.useRouteContext() as { forbidden?: boolean };
  const { id } = adminVendorUsersEditRoute.useParams();
  if (context.forbidden) return <Forbidden />;
  return <VendorUserFormPage id={Number(id)} />;
}
