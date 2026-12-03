import { useToastStore } from "@/lib/hooks/useToast";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { UserFormDialog } from "../components/UserFormDialog";
import type { AdminUser } from "../types";

const createMutateAsync = vi.fn();
const updateMutateAsync = vi.fn();

vi.mock("@/features/role-management", async () =>
  (await import("./roleOptionsMock")).roleManagementMock(),
);

vi.mock("../hooks", () => ({
  useCreateUser: () => ({ mutateAsync: createMutateAsync, isPending: false }),
  useUpdateUser: () => ({ mutateAsync: updateMutateAsync, isPending: false }),
  useVendorOptions: () => ({
    data: {
      vendors: [
        { id: 1, code: "GDN", name: "PT Gardanet" },
        { id: 2, code: "ABC", name: "PT Abacus" },
      ],
      branches: [
        { id: 10, vendor_id: 1, branch_code: "MDN", branch_name: "Medan", region_code: "R1" },
        { id: 11, vendor_id: 1, branch_code: "JKT", branch_name: "Jakarta", region_code: "R2" },
        { id: 20, vendor_id: 2, branch_code: "SBY", branch_name: "Surabaya", region_code: "R3" },
      ],
    },
  }),
}));

const LOCAL_USER: AdminUser = {
  id: 5,
  username: "vendor.pic",
  full_name: "Vendor PIC",
  email: "pic@vendor.com",
  role: "VENDOR-USER",
  is_karyawan: false,
  auth_source: "local",
  vendor_id: 1,
  vendor_branch_id: 10,
  vendor_branch_name: "Medan",
  is_active: true,
  deleted_at: null,
  supervisor_id: null,
  approval_level: null,
  last_login_at: null,
};

beforeEach(() => {
  createMutateAsync.mockReset();
  updateMutateAsync.mockReset();
});

describe("UserFormDialog — Password Sementara visibility (Task 8)", () => {
  it("create mode offers no Local (vendor) option and points to User Vendor (Req 9.2)", () => {
    render(<UserFormDialog open onClose={vi.fn()} user={null} />);

    expect(screen.queryByText("Local (vendor)")).not.toBeInTheDocument();
    expect(screen.queryByText("Auth Source", { selector: "span" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "User Vendor" })).toHaveAttribute(
      "href",
      "/settings/admin/vendor-users",
    );
  });

  it("hides Password Sementara in create mode when auth_source is ldap (default)", () => {
    render(<UserFormDialog open onClose={vi.fn()} user={null} />);

    expect(screen.queryByText("Password Sementara")).not.toBeInTheDocument();
  });

  it("hides Password Sementara in edit mode, even for a local (vendor) user", () => {
    render(<UserFormDialog open onClose={vi.fn()} user={LOCAL_USER} />);

    expect(screen.queryByText("Password Sementara")).not.toBeInTheDocument();
  });

  it("disables Nama Pengguna and Auth Source fields in edit mode", () => {
    render(<UserFormDialog open onClose={vi.fn()} user={LOCAL_USER} />);

    expect(screen.getByDisplayValue(LOCAL_USER.username)).toBeDisabled();
    const authSourceSelect = screen.getByText("Local (vendor)").closest("select");
    expect(authSourceSelect).toBeDisabled();
  });
});

// ─── fe-coverage C2: submit paths ────────────────────────────────────────────

/** Find the control inside the Field <label> by its label text. */
function control(label: string): HTMLInputElement | HTMLSelectElement {
  const el = screen
    .getByText(label, { selector: "span" })
    .parentElement?.querySelector<HTMLInputElement | HTMLSelectElement>("input, select");
  if (!el) throw new Error(`control for "${label}" not found`);
  return el;
}

async function fillCommon(user: ReturnType<typeof userEvent.setup>) {
  await user.type(control("Nama Pengguna"), "budi.s");
  await user.type(control("Nama Lengkap"), "Budi Santoso");
  await user.type(control("Email"), "budi@cimb.local");
  await user.selectOptions(control("Role"), "ATM-USER");
  await user.type(control("Employee ID"), "E123");
}

describe("UserFormDialog — submit (fe-coverage C2)", () => {
  beforeEach(() => {
    useToastStore.setState({ toasts: [] });
  });

  it("creates an LDAP user without a temporary password, toasts and closes", async () => {
    createMutateAsync.mockResolvedValue({ id: 9 });
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(<UserFormDialog open onClose={onClose} user={null} />);

    await fillCommon(user);
    await user.click(screen.getByRole("button", { name: "Simpan" }));

    await waitFor(() => expect(createMutateAsync).toHaveBeenCalledTimes(1));
    expect(createMutateAsync.mock.calls[0]?.[0]).toMatchObject({
      username: "budi.s",
      role: "ATM-USER",
      auth_source: "ldap",
      temporary_password: undefined,
      vendor_id: null,
      employee_id: "E123",
    });
    expect(useToastStore.getState().toasts[0]).toMatchObject({
      type: "success",
      message: "Pengguna berhasil dibuat",
    });
    expect(onClose).toHaveBeenCalled();
  });

  it("updates an existing user without username/auth_source/password", async () => {
    updateMutateAsync.mockResolvedValue({ id: 5 });
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(
      <UserFormDialog
        open
        onClose={onClose}
        user={{ ...LOCAL_USER, employee_id: "V-1" } as AdminUser}
      />,
    );

    await user.clear(control("Nama Lengkap"));
    await user.type(control("Nama Lengkap"), "Vendor PIC Baru");
    await user.click(screen.getByRole("button", { name: "Simpan" }));

    await waitFor(() => expect(updateMutateAsync).toHaveBeenCalledTimes(1));
    const { id, payload } = updateMutateAsync.mock.calls[0]?.[0] as {
      id: number;
      payload: Record<string, unknown>;
    };
    expect(id).toBe(5);
    expect(payload).toMatchObject({ full_name: "Vendor PIC Baru", vendor_id: 1 });
    expect(payload).not.toHaveProperty("username");
    expect(payload).not.toHaveProperty("auth_source");
    expect(payload).not.toHaveProperty("temporary_password");
    expect(useToastStore.getState().toasts[0]).toMatchObject({
      message: "Pengguna berhasil diperbarui",
    });
    expect(onClose).toHaveBeenCalled();
  });

  it("maps a server field error onto the field and keeps the dialog open", async () => {
    createMutateAsync.mockRejectedValue({
      status: 422,
      message: "Validasi gagal",
      details: [{ field: "username", message: "Username sudah dipakai" }],
    });
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(<UserFormDialog open onClose={onClose} user={null} />);

    await fillCommon(user);
    await user.click(screen.getByRole("button", { name: "Simpan" }));

    expect(await screen.findByText("Username sudah dipakai")).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("sends vendor_branch_id null for 'Semua cabang' and for non-vendor users", async () => {
    createMutateAsync.mockResolvedValue({ id: 12 });
    const user = userEvent.setup();
    render(<UserFormDialog open onClose={vi.fn()} user={null} />);

    await fillCommon(user);
    await user.click(screen.getByRole("button", { name: "Simpan" }));

    await waitFor(() => expect(createMutateAsync).toHaveBeenCalledTimes(1));
    expect(createMutateAsync.mock.calls[0]?.[0]).toMatchObject({ vendor_branch_id: null });
  });

  it("never offers vendor roles (Req 9.2)", () => {
    render(<UserFormDialog open onClose={vi.fn()} user={null} />);
    const roles = Array.from(control("Role").querySelectorAll("option"))
      .map((o) => o.getAttribute("value"))
      .filter(Boolean);

    expect(roles).toEqual(["ADMIN", "ATM-USER"]);
  });

  it("editing a vendor user hides Role, Vendor and Cabang but sends them unchanged (Req 9.1)", async () => {
    updateMutateAsync.mockResolvedValue({ id: 5 });
    const user = userEvent.setup();
    render(<UserFormDialog open onClose={vi.fn()} user={{ ...LOCAL_USER, employee_id: "V-1" }} />);

    for (const label of ["Role", "Vendor", "Cabang"]) {
      expect(screen.queryByText(label, { selector: "span" })).not.toBeInTheDocument();
    }
    await user.click(screen.getByRole("button", { name: "Simpan" }));

    await waitFor(() => expect(updateMutateAsync).toHaveBeenCalledTimes(1));
    const { payload } = updateMutateAsync.mock.calls[0]?.[0] as {
      payload: Record<string, unknown>;
    };
    expect(payload).toMatchObject({ role: "VENDOR-USER", vendor_id: 1, vendor_branch_id: 10 });
  });

  it("editing an internal user still shows the Role field", () => {
    const internal: AdminUser = {
      ...LOCAL_USER,
      role: "ATM-USER",
      auth_source: "ldap",
      vendor_id: null,
      vendor_branch_id: null,
    };
    render(<UserFormDialog open onClose={vi.fn()} user={internal} />);

    expect(control("Role")).toHaveValue("ATM-USER");
  });

  it("shows a backend portal-mismatch 422 on the Role field and keeps the dialog open", async () => {
    createMutateAsync.mockRejectedValue({
      status: 422,
      message: "Validasi gagal",
      details: [{ field: "role", message: "Peran tidak sesuai dengan jenis pengguna" }],
    });
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(<UserFormDialog open onClose={onClose} user={null} />);

    await fillCommon(user);
    await user.click(screen.getByRole("button", { name: "Simpan" }));

    expect(await screen.findByText("Peran tidak sesuai dengan jenis pengguna")).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("shows a toast for a non-field server error and keeps the dialog open", async () => {
    createMutateAsync.mockRejectedValue({ status: 500, message: "Terjadi kesalahan internal" });
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(<UserFormDialog open onClose={onClose} user={null} />);

    await fillCommon(user);
    await user.click(screen.getByRole("button", { name: "Simpan" }));

    await waitFor(() =>
      expect(useToastStore.getState().toasts[0]).toMatchObject({
        type: "error",
        message: "Terjadi kesalahan internal",
      }),
    );
    expect(onClose).not.toHaveBeenCalled();
  });
});
