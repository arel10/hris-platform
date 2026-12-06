import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { PayrollPeriodsClient } from "./payroll-periods-client";

export default async function PayrollPage() {
  const me = await requireMe();
  if (scopeOf(me, "payroll.read") !== "ALL") {
    if (can(me, "payslip.read")) {
      redirect("/payroll/payslips");
    }
    redirect("/forbidden");
  }
  return <PayrollPeriodsClient canManage={scopeOf(me, "payroll.manage") === "ALL"} />;
}
