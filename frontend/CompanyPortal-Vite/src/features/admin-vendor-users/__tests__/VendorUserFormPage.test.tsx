import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createVendorUser, getVendorUser, getVendorUserOptions } from "../api";
import { VendorUserFormPage } from "../components/VendorUserFormPage";
import { OPTIONS, vendorUser } from "./fixtures";

const navigate = vi.fn();

vi.mock("../api", () => ({
  createVendorUser: vi.fn(),
  updateVendorUser: vi.fn(),
  getVendorUser: vi.fn(),
  getVendorUserOptions: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigate,
  Link: ({
    to,
    children,
    ...rest
  }: {
    to: string;
    children: React.ReactNode;
    [key: string]: unknown;
  }) => (
    <a href={to} {...rest}>
      {children}
    </a>
  ),
}));

const LIST = { to: "/settings/admin/vendor-users" };

function renderPage(id?: number) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <VendorUserFormPage id={id} />
    </QueryClientProvider>,
  );
  return userEvent.setup();
}

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(getVendorUserOptions).mockResolvedValue(OPTIONS);
});

describe("VendorUserFormPage", () => {
  it("renders breadcrumb navigation and navigates back on Escape", async () => {
    const user = renderPage();

    const breadcrumb = screen.getByRole("navigation", { name: "Breadcrumb" });
    expect(within(breadcrumb).getByRole("link", { name: "Pengaturan" })).toHaveAttribute(
      "href",
      "/settings",
    );
    expect(within(breadcrumb).getByRole("link", { name: "User Vendor" })).toHaveAttribute(
      "href",
      "/settings/admin/vendor-users",
    );
    expect(within(breadcrumb).getByText("Tambah User Vendor")).toHaveAttribute(
      "aria-current",
      "page",
    );

    await user.keyboard("{Escape}");
    expect(navigate).toHaveBeenCalledWith(LIST);
  });

  it("shows the temporary password after create and leaves only once it is closed (Req 3.4)", async () => {
    vi.mocked(createVendorUser).mockResolvedValue({
      user: vendorUser(),
      temporary_password: "Abcd1234Efgh5678",
    });
    const user = renderPage();

    await user.type(await screen.findByLabelText(/^Nama Pengguna/), "budi");
    await user.type(screen.getByLabelText(/^Nama lengkap/), "Budi Santoso");
    await user.type(screen.getByLabelText(/^Email/), "budi@vendor.test");
    await user.selectOptions(screen.getByLabelText(/^Vendor/), "1");
    await user.selectOptions(screen.getByLabelText(/^Role/), "VENDOR-USER");
    await user.click(screen.getByRole("button", { name: "Daftarkan" }));

    const dialog = await screen.findByRole("dialog", { name: "Password sementara" });
    expect(dialog.querySelector("code")?.textContent).toBe("Abcd1234Efgh5678");
    expect(navigate).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Saya sudah menyimpan password" }));
    expect(navigate).toHaveBeenCalledWith(LIST);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("loads the user in edit mode", async () => {
    vi.mocked(getVendorUser).mockResolvedValue(vendorUser());
    renderPage(5);

    expect(await screen.findByDisplayValue("Budi Santoso")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Ubah User Vendor" })).toBeInTheDocument();
    expect(getVendorUser).toHaveBeenCalledWith(5);
  });

  it("fetches vendor-scoped branches and vaults when a vendor is selected (Req 3.2)", async () => {
    vi.mocked(getVendorUserOptions).mockImplementation(async (vendorId?: number) =>
      vendorId === undefined ? { ...OPTIONS, branches: [], vaults: [] } : OPTIONS,
    );
    const user = renderPage();

    const vendorSelect = await screen.findByLabelText(/^Vendor/);
    await user.selectOptions(vendorSelect, "1");

    await waitFor(() => expect(getVendorUserOptions).toHaveBeenCalledWith(1));
    const branchSelect = screen.getByLabelText(/^Cabang/);
    expect(
      await within(branchSelect).findByRole("option", { name: "Medan (MDN)" }),
    ).toBeInTheDocument();

    await user.selectOptions(branchSelect, "10");
    await user.click(screen.getByRole("radio", { name: "Pilih vault tertentu" }));
    expect(await screen.findByRole("checkbox", { name: /Vault Medan 1/ })).toBeInTheDocument();
  });

  it("shows a load error and retries", async () => {
    vi.mocked(getVendorUserOptions).mockRejectedValueOnce({ status: 500, message: "x" });
    const user = renderPage();

    expect(await screen.findByRole("alert")).toHaveTextContent("Data tidak dapat dimuat");
    await user.click(screen.getByRole("button", { name: "Coba lagi" }));

    await waitFor(() => expect(screen.getByLabelText(/^Nama Pengguna/)).toBeInTheDocument());
  });
});
