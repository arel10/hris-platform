import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { EmployeesClient } from "./employees-client";
import { SelfEmployeeClient } from "./self-employee-client";

export default async function EmployeesPage() {
  const me = await requireMe("employee.read");
  const readScope = scopeOf(me, "employee.read");

  // Karyawan dengan scope SELF langsung melihat halaman pribadi "Data Saya" sesuai izin yang diberikan.
  if (readScope === "SELF") {
    return (
      <SelfEmployeeClient
        selfUserId={me.id}
        updateScope={scopeOf(me, "employee.update")}
        canReadBankTax={can(me, "employee.payroll_info.read")}
        canUpdateBankTax={scopeOf(me, "employee.payroll_info.update") === "ALL"}
        canReadSalary={can(me, "payroll.read")}
        canManageSalary={scopeOf(me, "payroll.manage") === "ALL"}
        canReadDocs={can(me, "employee.document.read")}
        canManageDocs={scopeOf(me, "employee.document.manage") === "ALL"}
      />
    );
  }

  return (
    <EmployeesClient
      readScope={readScope}
      canCreate={can(me, "employee.create")}
      canImport={scopeOf(me, "employee.import") === "ALL"}
      canExport={can(me, "employee.export")}
      canAssignRole={can(me, "system.manage")}
    />
  );
}
