import { Suspense } from "react";
import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { ComponentsClient } from "./components-client";

export default async function PayrollComponentsPage() {
  const me = await requireMe();
  const canRead = can(me, "payroll.read") || can(me, "payroll.config") || can(me, "payroll.manage");
  if (!canRead) {
    redirect("/forbidden");
  }
  return (
    <Suspense fallback={<div className="h-64 animate-pulse rounded-2xl bg-subtle" />}>
      <ComponentsClient
        canConfig={scopeOf(me, "payroll.config") === "ALL"}
        canManage={scopeOf(me, "payroll.manage") === "ALL"}
        canAdjustments={scopeOf(me, "payroll.read") === "ALL"}
      />
    </Suspense>
  );
}
