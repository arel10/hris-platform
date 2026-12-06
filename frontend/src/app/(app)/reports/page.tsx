import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { ReportsClient } from "./reports-client";

export default async function ReportsPage() {
  const me = await requireMe();
  const hrScope = scopeOf(me, "report.hr");
  const canHR = can(me, "report.hr");
  const canPayroll = scopeOf(me, "report.payroll") === "ALL";
  if (!canHR && !canPayroll) {
    redirect("/forbidden");
  }
  return <ReportsClient canHR={canHR} canPayroll={canPayroll} hrScope={hrScope} />;
}
