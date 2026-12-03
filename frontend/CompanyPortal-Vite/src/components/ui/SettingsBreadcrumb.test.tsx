import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { PageHeader } from "./PageHeader";
import { SettingsBreadcrumb, type SettingsBreadcrumbItem } from "./SettingsBreadcrumb";

// Mock Link as plain <a> to avoid requiring a full RouterProvider in unit tests
vi.mock("@tanstack/react-router", () => ({
  Link: ({
    to,
    children,
    params: _params,
    search: _search,
    ...rest
  }: {
    to: string;
    children: ReactNode;
    params?: unknown;
    search?: unknown;
  }) => (
    <a href={to} {...rest}>
      {children}
    </a>
  ),
}));

describe("SettingsBreadcrumb", () => {
  it("merender null jika items kosong", () => {
    const { container } = render(<SettingsBreadcrumb items={[]} />);
    expect(container).toBeEmptyDOMElement();
  });

  it('merender item link dengan href yang sesuai dan separator / (aria-hidden="true")', () => {
    const items: SettingsBreadcrumbItem[] = [
      { label: "Pengaturan", to: "/settings" },
      { label: "Manajemen Pengguna", to: "/settings/admin/users" },
      { label: "Tambah Pengguna" },
    ];

    render(<SettingsBreadcrumb items={items} />);

    const nav = screen.getByRole("navigation", { name: "Breadcrumb" });
    expect(nav).toBeInTheDocument();

    const links = within(nav).getAllByRole("link");
    expect(links).toHaveLength(2);
    expect(links[0]).toHaveTextContent("Pengaturan");
    expect(links[0]).toHaveAttribute("href", "/settings");
    expect(links[1]).toHaveTextContent("Manajemen Pengguna");
    expect(links[1]).toHaveAttribute("href", "/settings/admin/users");

    // Separators check
    const separators = nav.querySelectorAll("li[aria-hidden='true']");
    expect(separators).toHaveLength(2);
    for (const sep of separators) {
      expect(sep).toHaveTextContent("/");
    }
  });

  it('item terakhir memiliki aria-current="page" dan bukan link', () => {
    const items: SettingsBreadcrumbItem[] = [
      { label: "Pengaturan", to: "/settings" },
      { label: "Daftar Vendor" },
    ];

    render(<SettingsBreadcrumb items={items} />);

    const nav = screen.getByRole("navigation", { name: "Breadcrumb" });
    const currentPage = within(nav).getByText("Daftar Vendor");

    expect(currentPage).toHaveAttribute("aria-current", "page");
    expect(currentPage.tagName.toLowerCase()).toBe("li");
    expect(within(nav).queryByRole("link", { name: "Daftar Vendor" })).not.toBeInTheDocument();
  });

  it("mendukung ariaLabel kustom jika disediakan", () => {
    const items: SettingsBreadcrumbItem[] = [
      { label: "Pengaturan", to: "/settings", ariaLabel: "Kembali ke pusat pengaturan" },
      { label: "User Vendor" },
    ];

    render(<SettingsBreadcrumb items={items} />);

    const link = screen.getByRole("link", { name: "Kembali ke pusat pengaturan" });
    expect(link).toBeInTheDocument();
    expect(link).toHaveAttribute("href", "/settings");
  });

  it("dapat difokuskan menggunakan navigasi keyboard", async () => {
    const user = userEvent.setup();
    const items: SettingsBreadcrumbItem[] = [
      { label: "Pengaturan", to: "/settings" },
      { label: "Role Management" },
    ];

    render(<SettingsBreadcrumb items={items} />);

    await user.tab();
    expect(screen.getByRole("link", { name: "Pengaturan" })).toHaveFocus();
  });
});

describe("PageHeader with Breadcrumbs integration", () => {
  it("merender nav breadcrumb dan judul h1 saat prop breadcrumbs diberikan", () => {
    const breadcrumbs: SettingsBreadcrumbItem[] = [
      { label: "Pengaturan", to: "/settings" },
      { label: "Manajemen Pengguna" },
    ];

    render(
      <PageHeader
        title="Manajemen Pengguna"
        breadcrumbs={breadcrumbs}
        description="Kelola akun internal dan otorisasi role sistem."
      />,
    );

    const nav = screen.getByRole("navigation", { name: "Breadcrumb" });
    expect(nav).toBeInTheDocument();

    const link = within(nav).getByRole("link", { name: "Pengaturan" });
    expect(link).toHaveAttribute("href", "/settings");

    const heading = screen.getByRole("heading", { level: 1, name: "Manajemen Pengguna" });
    expect(heading).toBeInTheDocument();

    expect(screen.getByText("Kelola akun internal dan otorisasi role sistem.")).toBeInTheDocument();
  });

  it("tetap merender eyebrow jika breadcrumbs tidak diberikan (backward-compatible)", () => {
    render(
      <PageHeader
        eyebrow="SISTEM"
        title="Audit Log"
        description="Rekam jejak seluruh aktivitas pengguna."
      />,
    );

    expect(screen.queryByRole("navigation", { name: "Breadcrumb" })).not.toBeInTheDocument();
    expect(screen.getByText("SISTEM")).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1, name: "Audit Log" })).toBeInTheDocument();
  });

  it("memprioritaskan breadcrumbs di atas eyebrow jika keduanya diberikan", () => {
    render(
      <PageHeader
        eyebrow="SISTEM"
        breadcrumbs={[{ label: "Pengaturan", to: "/settings" }, { label: "Hak Akses" }]}
        title="Hak Akses"
      />,
    );

    expect(screen.getByRole("navigation", { name: "Breadcrumb" })).toBeInTheDocument();
    expect(screen.queryByText("SISTEM")).not.toBeInTheDocument();
  });
});
