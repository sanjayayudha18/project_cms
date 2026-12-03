/**
 * Zod schema for the vendor user create/edit form, mirroring the server rules in
 * backend/internal/auth/vendor_user_admin.go (R3.5-3.7): vendor required, vault mode
 * `selected` needs a branch and at least one vault. Username is only editable on create.
 */
import { z } from "zod";

export type VendorUserFormMode = "create" | "edit";

const baseSchema = z.object({
  username: z.string().max(50, "Maksimal 50 karakter"),
  full_name: z.string().min(1, "Wajib diisi").max(200, "Maksimal 200 karakter"),
  email: z.string().min(1, "Wajib diisi").email("Format email tidak valid"),
  vendor_id: z.number().int().nullable(),
  vendor_branch_id: z.number().int().nullable(),
  role: z.string().min(1, "Wajib dipilih"),
  vault_mode: z.enum(["branch_all", "selected"]),
  vault_ids: z.array(z.number().int()),
});

export type VendorUserFormValues = z.infer<typeof baseSchema>;

export function buildVendorUserFormSchema(mode: VendorUserFormMode) {
  return baseSchema.superRefine((v, ctx) => {
    const issue = (path: keyof VendorUserFormValues, message: string) =>
      ctx.addIssue({ code: z.ZodIssueCode.custom, path: [path], message });

    if (mode === "create" && v.username.trim() === "") issue("username", "Wajib diisi");
    if (v.vendor_id === null) issue("vendor_id", "Wajib dipilih");
    if (v.vault_mode === "selected") {
      if (v.vendor_branch_id === null)
        issue("vendor_branch_id", "Pilih cabang untuk memilih vault");
      else if (v.vault_ids.length === 0) issue("vault_ids", "Pilih minimal satu vault");
    }
  });
}
