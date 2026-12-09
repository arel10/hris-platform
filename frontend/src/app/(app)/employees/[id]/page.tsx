import { Suspense } from "react";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { EmployeeDetailClient } from "./employee-detail-client";

export default async function EmployeeDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const [me, { id }] = await Promise.all([requireMe("employee.read"), params]);
  return (
    <Suspense fallback={<div className="h-32 animate-pulse rounded-xl bg-surface" />}>
      <EmployeeDetailClient
        employeeId={id}
        selfUserId={me.id}
        updateScope={scopeOf(me, "employee.update")}
        canResendActivation={scopeOf(me, "employee.create") === "ALL"}
        canStatus={scopeOf(me, "employee.status") === "ALL"}
        canReadBankTax={can(me, "employee.payroll_info.read")}
        canUpdateBankTax={scopeOf(me, "employee.payroll_info.update") === "ALL"}
        canReadSalary={can(me, "payroll.read")}
        canManageSalary={scopeOf(me, "payroll.manage") === "ALL"}
        canReadDocs={can(me, "employee.document.read")}
        canManageDocs={scopeOf(me, "employee.document.manage") === "ALL"}
        canSystemManage={scopeOf(me, "system.manage") === "ALL"}
      />
    </Suspense>
  );
}
