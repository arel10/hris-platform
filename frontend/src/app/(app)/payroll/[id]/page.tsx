import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { scopeOf } from "@/lib/types";
import { PayrollDetailClient } from "./payroll-detail-client";

export default async function PayrollDetailPage({ params }: { params: Promise<{ id: string }> }) {
  const me = await requireMe();
  if (scopeOf(me, "payroll.read") !== "ALL") {
    redirect("/forbidden");
  }
  const { id } = await params;
  return (
    <PayrollDetailClient
      periodId={id}
      currentUserId={me.id}
      canBypassSoD={scopeOf(me, "system.manage") === "ALL"}
      canManage={scopeOf(me, "payroll.manage") === "ALL"}
      canCalculate={scopeOf(me, "payroll.calculate") === "ALL"}
      canVerify={scopeOf(me, "payroll.verify") === "ALL"}
      canApprove={scopeOf(me, "payroll.approve") === "ALL"}
      canLock={scopeOf(me, "payroll.lock") === "ALL"}
      canExport={scopeOf(me, "payroll.export") === "ALL"}
    />
  );
}
