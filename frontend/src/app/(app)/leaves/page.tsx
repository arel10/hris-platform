import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { LeavesClient } from "./leaves-client";

export default async function LeavesPage() {
  const me = await requireMe();
  const canRead = can(me, "leave.read");
  const canCreate = can(me, "leave.create");
  if (!canRead && !canCreate) {
    redirect("/forbidden");
  }
  const readScope = canRead ? scopeOf(me, "leave.read") : "SELF";
  return (
    <LeavesClient
      readScope={readScope}
      canCreate={canCreate}
      canManage={can(me, "leave.manage")}
      myEmployeeId={me.employee_id ?? null}
    />
  );
}
