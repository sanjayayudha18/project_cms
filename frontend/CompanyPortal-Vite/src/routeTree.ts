// Route tree, kept out of main.tsx so tests can build a router from it (FE-05 T-D1).
import { rootRoute } from "./routes/__root";
import { authRoute } from "./routes/_auth";
import { protectedRoute } from "./routes/_protected";
import { approvalsRoute } from "./routes/approvals";
import { atmPortalRoute } from "./routes/atm-portal";
import { atmProfileRoute } from "./routes/atm-portal.$terminalId";
import { auditLogsRoute } from "./routes/audit-logs";
import { cashCountRoute } from "./routes/cash-count/index";
import { cashCountParametersRoute } from "./routes/cash-count/parameters";
import { cashCountPicsRoute } from "./routes/cash-count/pics";
import { cashFlowRoute } from "./routes/cash-flow";
import { vaultPlanDetailRoute, vaultPlanListRoute } from "./routes/cit/vault-plans";
import { dsrLateReportRoute } from "./routes/dsr-late-report";
import { eodMonitoringRoute } from "./routes/eod-monitoring";
import { exportPreviewRoute, myExportsRoute } from "./routes/exports";
import { dmaaForecastRoute } from "./routes/forecasting/dmaa-forecast";
import { forecastingRoute } from "./routes/forecasting/index";
import { indexRoute } from "./routes/index";
import { invoiceRoute } from "./routes/invoice/index";
import { loginRoute } from "./routes/login";
import { replenishmentRoute } from "./routes/replenishment";
import { forecastBrowserRoute } from "./routes/replenishment/forecast-browser";
import { vendorRequestDetailRoute } from "./routes/replenishment/vendor-requests/$id";
import { vendorRequestListRoute } from "./routes/replenishment/vendor-requests/index";
import { vendorRequestNewRoute } from "./routes/replenishment/vendor-requests/new";
import { settingsRoute } from "./routes/settings";
import { adminAcmAreasRoute } from "./routes/settings/admin/acm-areas";
import { adminATMsRoute } from "./routes/settings/admin/atms";
import { adminExportsRoute } from "./routes/settings/admin/exports";
import { adminHolidaysRoute } from "./routes/settings/admin/holidays";
import { adminMasterDataIORoute } from "./routes/settings/admin/master-data-io";
import { adminPksRoute } from "./routes/settings/admin/pks";
import { adminPksTypesRoute } from "./routes/settings/admin/pks-types";
import { adminRegionsRoute } from "./routes/settings/admin/regions";
import { adminUsersRoute } from "./routes/settings/admin/users";
import { adminUsersNewRoute } from "./routes/settings/admin/users-new";
import { adminVendorBranchDetailRoute } from "./routes/settings/admin/vendor-branch-detail";
import { adminVendorBranchEditRoute } from "./routes/settings/admin/vendor-branch-edit";
import { adminVendorDetailRoute } from "./routes/settings/admin/vendor-detail";
import { adminVendorUsersRoute } from "./routes/settings/admin/vendor-users";
import { adminVendorUsersEditRoute } from "./routes/settings/admin/vendor-users-edit";
import { adminVendorUsersNewRoute } from "./routes/settings/admin/vendor-users-new";
import { adminVendorsRoute } from "./routes/settings/admin/vendors";
import { rbacDelegationsRoute } from "./routes/settings/rbac/delegations";
import { rbacLeavesRoute } from "./routes/settings/rbac/leaves";
import { rbacPoliciesRoute } from "./routes/settings/rbac/policies";
import { rbacUsersRoute } from "./routes/settings/rbac/users";
import { rolesRoute } from "./routes/settings/roles";

// ─── Route Tree ───────────────────────────────────────────────────────────────

export const routeTree = rootRoute.addChildren([
  authRoute.addChildren([loginRoute]),
  protectedRoute.addChildren([
    indexRoute,
    atmPortalRoute,
    atmProfileRoute,
    cashFlowRoute,
    vaultPlanListRoute,
    vaultPlanDetailRoute,
    replenishmentRoute,
    dsrLateReportRoute,
    forecastBrowserRoute,
    vendorRequestNewRoute,
    vendorRequestListRoute,
    vendorRequestDetailRoute,
    forecastingRoute,
    dmaaForecastRoute,
    invoiceRoute,
    cashCountRoute,
    cashCountParametersRoute,
    cashCountPicsRoute,
    eodMonitoringRoute,
    auditLogsRoute,
    settingsRoute,
    adminUsersRoute,
    adminUsersNewRoute,
    adminVendorUsersRoute,
    adminVendorUsersNewRoute,
    adminVendorUsersEditRoute,
    adminVendorsRoute,
    adminVendorDetailRoute,
    adminVendorBranchDetailRoute,
    adminVendorBranchEditRoute,
    adminMasterDataIORoute,
    adminExportsRoute,
    myExportsRoute,
    exportPreviewRoute,
    adminATMsRoute,
    adminRegionsRoute,
    adminPksRoute,
    adminPksTypesRoute,
    adminHolidaysRoute,
    adminAcmAreasRoute,
    approvalsRoute,
    rbacUsersRoute,
    rbacDelegationsRoute,
    rbacLeavesRoute,
    rbacPoliciesRoute,
    rolesRoute,
  ]),
]);
