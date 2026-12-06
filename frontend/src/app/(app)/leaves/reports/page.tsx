import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { LeaveReportsClient } from "./leave-reports-client";

export default async function LeaveReportsPage() {
  const me = await requireMe();
  const canReport = can(me, "report.hr") || can(me, "leave.manage");
  if (!canReport) {
    redirect("/forbidden");
  }
  const canFilterDept = scopeOf(me, "report.hr") === "ALL" || scopeOf(me, "leave.manage") === "ALL";
  return (
    <LeaveReportsClient
      canManage={scopeOf(me, "leave.manage") === "ALL"}
      canFilterDept={canFilterDept}
    />
  );
}
