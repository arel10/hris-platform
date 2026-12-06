import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { ApprovalsClient } from "./approvals-client";

export default async function ApprovalsPage() {
  const me = await requireMe();
  // Tidak memblokir secara statis di server page karena karyawan yang ditunjuk sebagai delegatee aktif
  // tetap berhak mengakses /approvals/inbox (verifikasi final dilakukan oleh backend /approvals/inbox).
  return (
    <ApprovalsClient
      canDelegate={can(me, "approval.delegate")}
      delegateAll={scopeOf(me, "approval.delegate") === "ALL"}
      myEmployeeId={me.employee_id ?? null}
    />
  );
}
