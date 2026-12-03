import { useToastStore } from "@/lib/hooks/useToast";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  disableVendorUser,
  enableVendorUser,
  getVendorUserOptions,
  listVendorUsers,
  resetVendorUserPassword,
} from "../api";
import { VendorUsersPage } from "../components/VendorUsersPage";
import type { VendorUser } from "../types";
import { OPTIONS, vendorUser } from "./fixtures";

const navigate = vi.fn();
let search: Record<string, unknown> = {};

vi.mock("../api", () => ({
  listVendorUsers: vi.fn(),
  getVendorUserOptions: vi.fn(),
  disableVendorUser: vi.fn(),
  enableVendorUser: vi.fn(),
  resetVendorUserPassword: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigate,
  useSearch: () => search,
  Link: ({
    to,
    children,
    params,
  }: { to: string; children: React.ReactNode; params?: { id: string } }) => (
    <a href={to.replace("$id", params?.id ?? "")}>{children}</a>
  ),
}));

const list = vi.mocked(listVendorUsers);
const reset = vi.mocked(resetVendorUserPassword);

function page(items: VendorUser[], total = items.length) {
  return { items, total, page: 1, page_size: 25 };
}

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <VendorUsersPage />
    </QueryClientProvider>,
  );
  return { client, user: userEvent.setup() };
}

const inDialog = (name: string) => within(screen.getByRole("dialog")).getByRole("button", { name });

beforeEach(() => {
  vi.resetAllMocks();
  search = {};
  vi.mocked(getVendorUserOptions).mockResolvedValue(OPTIONS);
  list.mockResolvedValue(page([vendorUser()]));
  useToastStore.setState({ toasts: [] });
});

describe("VendorUsersPage — four states (Req 2.1)", () => {
  it("shows a busy skeleton while loading", () => {
    list.mockReturnValue(new Promise(() => {}));
    renderPage();

    expect(screen.getByLabelText("Memuat daftar user vendor")).toHaveAttribute("aria-busy", "true");
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows an error with a retry that loads the list", async () => {
    list.mockRejectedValueOnce({ status: 500, message: "x" });
    const { user } = renderPage();

    expect(await screen.findByRole("alert")).toHaveTextContent("Gagal memuat daftar user vendor");
    await user.click(screen.getByRole("button", { name: "Coba Lagi" }));

    expect(await screen.findByRole("table")).toBeInTheDocument();
  });

  it("offers registration when there is no vendor user at all", async () => {
    list.mockResolvedValue(page([]));
    const { user } = renderPage();

    expect(await screen.findByText("Belum ada user vendor")).toBeInTheDocument();
    const buttons = screen.getAllByRole("button", { name: "Daftarkan User Vendor" });
    expect(buttons).toHaveLength(2);
    await user.click(buttons[1] as HTMLElement);
    expect(navigate).toHaveBeenCalledWith({ to: "/settings/admin/vendor-users/new" });
  });

  it("explains an empty result under a filter without the extra button", async () => {
    search = { q: "zzz" };
    list.mockResolvedValue(page([]));
    renderPage();

    expect(
      await screen.findByText("Tidak ada user vendor yang sesuai dengan filter saat ini"),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "Daftarkan User Vendor" })).toHaveLength(1);
  });

  it("renders rows with scope, status and a per-user edit link", async () => {
    renderPage();

    const row = (await screen.findByRole("cell", { name: "budi" })).closest("tr") as HTMLElement;
    expect(row).toHaveTextContent("PT Gardanet");
    expect(row).toHaveTextContent("1 vault dipilih");
    expect(within(row).getByText("Aktif")).toBeInTheDocument();
    expect(within(row).getByRole("link", { name: "Ubah budi" })).toHaveAttribute(
      "href",
      "/settings/admin/vendor-users/5",
    );
    expect(within(row).queryByText("Vault tidak berlaku")).not.toBeInTheDocument();
  });

  it("flags an invalid vault assignment with icon and text (Req 2.3)", async () => {
    list.mockResolvedValue(page([vendorUser({ assignment_invalid: true })]));
    renderPage();

    const badge = await screen.findByText("Vault tidak berlaku");
    expect(badge.querySelector("svg")).toBeInTheDocument();
  });
});

describe("VendorUsersPage — filters and paging (Req 2.2)", () => {
  it("passes the query-string filters to the API and fetches vendor-scoped branch options", async () => {
    search = { status: "all", vendor_id: 1, q: "bud", page: 2 };
    renderPage();

    await screen.findByRole("table");
    expect(list).toHaveBeenCalledWith(
      expect.objectContaining({ status: "all", vendor_id: 1, q: "bud", page: 2 }),
    );
    expect(getVendorUserOptions).toHaveBeenCalledWith(1);
  });

  it("writes a debounced search to the URL", async () => {
    const { user } = renderPage();

    await user.type(screen.getByLabelText("Cari"), "ani");

    await waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: ".", search: { q: "ani" } }));
    expect(navigate).toHaveBeenCalledTimes(1);
  });

  it("pages forward and disables Sebelumnya on page 1", async () => {
    list.mockResolvedValue(page([vendorUser()], 60));
    const { user } = renderPage();

    expect(await screen.findByText("Halaman 1 dari 3 (60 user)")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sebelumnya" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Berikutnya" }));
    expect(navigate).toHaveBeenCalledWith({ to: ".", search: { page: 2 } });
  });
});

describe("VendorUsersPage — row actions (Req 5.1)", () => {
  it("resets a password after confirmation, shows it once and keeps it out of the caches", async () => {
    const secret = "Zyxw9876Vuts5432";
    reset.mockResolvedValue(secret);
    const { user, client } = renderPage();

    await user.click(await screen.findByRole("button", { name: "Reset password budi" }));
    expect(reset).not.toHaveBeenCalled();
    await user.click(inDialog("Reset password"));

    const dialog = await screen.findByRole("dialog", { name: "Password sementara" });
    expect(dialog.querySelector("code")?.textContent).toBe(secret);
    expect(reset).toHaveBeenCalledWith(5);
    const cached = () =>
      JSON.stringify([
        client
          .getQueryCache()
          .getAll()
          .map((q) => q.state.data),
        client
          .getMutationCache()
          .getAll()
          .map((m) => m.state.data),
        { ...localStorage, ...sessionStorage },
      ]);
    await waitFor(() => expect(cached()).not.toContain(secret));

    await user.click(within(dialog).getByRole("button", { name: "Saya sudah menyimpan password" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(document.body).not.toHaveTextContent("Zyxw");
  });

  it.each([
    ["Nonaktifkan", true, disableVendorUser, 'User "budi" dinonaktifkan'],
    ["Aktifkan", false, enableVendorUser, 'User "budi" diaktifkan'],
  ])("%s calls the API after confirmation", async (label, isActive, apiCall, message) => {
    search = { status: "all" };
    list.mockResolvedValue(page([vendorUser({ is_active: isActive })]));
    const { user } = renderPage();

    await user.click(await screen.findByRole("button", { name: `${label} budi` }));
    await user.click(inDialog(label));

    await waitFor(() => expect(apiCall).toHaveBeenCalledWith(5));
    await waitFor(() =>
      expect(useToastStore.getState().toasts[0]).toMatchObject({ type: "success", message }),
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("Batal runs nothing", async () => {
    const { user } = renderPage();

    await user.click(await screen.findByRole("button", { name: "Nonaktifkan budi" }));
    await user.click(inDialog("Batal"));

    expect(disableVendorUser).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("toasts a failed action and shows no password", async () => {
    reset.mockRejectedValue({ status: 500, message: "Gagal reset" });
    const { user } = renderPage();

    await user.click(await screen.findByRole("button", { name: "Reset password budi" }));
    await user.click(inDialog("Reset password"));

    await waitFor(() =>
      expect(useToastStore.getState().toasts[0]).toMatchObject({
        type: "error",
        message: "Gagal reset",
      }),
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});
